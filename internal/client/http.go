// Package client 实现新片场 CLI v1 的 HTTP 协议、凭据存储与自动续期。
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"
)

// Version 由 commands 包在构建时注入后同步到这里，用于 User-Agent。
var Version = "dev"

// DebugResponses 仅供测试定位协议问题；不输出正文。
var DebugResponses = false

// 退出码约定：1 一般错误，2 参数错误，3 认证问题，4 权限不足，5 可重试的服务端/网络问题。
const (
	ExitGeneral   = 1
	ExitUsage     = 2
	ExitAuth      = 3
	ExitForbidden = 4
	ExitRetryable = 5
)

// Error 是可安全输出的错误：不含令牌、不含远端原始正文。
type Error struct {
	Code          string `json:"code"`
	Message       string `json:"message"`
	Retryable     bool   `json:"retryable"`
	RequiredScope string `json:"required_scope,omitempty"`
	RequestID     string `json:"request_id,omitempty"`
	HTTPStatus    int    `json:"http_status,omitempty"`
	WebURL        string `json:"web_url,omitempty"` // 需要用户去网页完成时给出的地址
	Exit          int    `json:"-"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Failure 创建本地错误。
func Failure(code, message string, exit int) *Error {
	return &Error{Code: code, Message: message, Exit: exit}
}

// NormalizeServer 只允许 HTTPS；HTTP 仅限本机回环地址用于本地调试。
func NormalizeServer(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", Failure("invalid_server", "服务地址必须是不含凭据、查询或 fragment 的 URL", ExitUsage)
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	loopback := host == "localhost" || (ip != nil && ip.IsLoopback())
	// 本机联调：只对 XPC_CLI_LOCAL_HTTP 里显式列出的主机名允许 HTTP（例如指向 127.0.0.1 的本地域名）。
	localHost := false
	for _, h := range strings.Split(os.Getenv("XPC_CLI_LOCAL_HTTP"), ",") {
		if strings.EqualFold(strings.TrimSpace(h), host) {
			localHost = true
		}
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (loopback || localHost)) {
		return "", Failure("invalid_server", "服务地址必须使用 HTTPS（只有本机回环地址或 XPC_CLI_LOCAL_HTTP 指定的本地域名可以用 HTTP）", ExitUsage)
	}
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/v2/cli/v1")
	return strings.TrimRight(u.String(), "/"), nil
}

// Client 访问固定服务地址；不跟随重定向，避免令牌被带到其他站点。
type Client struct {
	Base string
	HTTP *http.Client
}

// New 创建客户端。
func New(server string, timeout time.Duration) (*Client, error) {
	base, err := NormalizeServer(server)
	if err != nil {
		return nil, err
	}
	return &Client{Base: base, HTTP: &http.Client{
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *Error          `json:"error"`
}

// UserAgent 标识 CLI 版本与平台。
func UserAgent() string {
	return fmt.Sprintf("xpc-cli/%s (%s; %s)", Version, runtime.GOOS, runtime.GOARCH)
}

// Request 是网关请求的完整描述。
type Request struct {
	Method         string
	Path           string
	Query          url.Values
	Body           interface{}
	Confirm        bool   // 用户已确认（写操作）
	DryRun         bool   // 只预览
	IdempotencyKey string // 写操作幂等键
}

// DoRequest 发送网关请求；需要登录的接口由调用方提供令牌。
func (c *Client) DoRequest(ctx context.Context, r Request, token string, out interface{}) error {
	headers := map[string]string{}
	if r.Confirm {
		headers["X-XPC-Confirm"] = "yes"
	}
	if r.DryRun {
		headers["X-XPC-Dry-Run"] = "1"
	}
	if r.IdempotencyKey != "" {
		headers["X-XPC-Idempotency-Key"] = r.IdempotencyKey
	}
	if !r.Confirm || r.DryRun {
		return c.do(ctx, r.Method, r.Path, r.Query, r.Body, headers, token, out)
	}
	// 真正执行的写操作：服务端最多等上游 60 秒，客户端至少等 90 秒；
	// 超时说明请求已发出但结果未知，不能当作可直接重试。
	wc := *c
	if wc.HTTP != nil && wc.HTTP.Timeout < WriteTimeout {
		h := *wc.HTTP
		h.Timeout = WriteTimeout
		wc.HTTP = &h
	}
	err := wc.do(ctx, r.Method, r.Path, r.Query, r.Body, headers, token, out)
	if e, ok := err.(*Error); ok && e.Code == "request_timeout" {
		return &Error{Code: "write_outcome_unknown", Message: "请求已发出但未等到结果，操作可能已经生效；请先查询确认，需要重试时用同一个 --idempotency-key", Exit: ExitGeneral}
	}
	return err
}

// WriteTimeout 是写操作的最短等待时间。
var WriteTimeout = 90 * time.Second

// Do 发送一次请求；token 为空表示匿名端点。path 以 /v2/cli/v1 之后的部分传入。
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body interface{}, token string, out interface{}) error {
	return c.do(ctx, method, path, query, body, nil, token, out)
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body interface{}, headers map[string]string, token string, out interface{}) error {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, "..") {
		return Failure("invalid_path", "无效 API 路径", ExitUsage)
	}
	target := c.Base + "/v2/cli/v1" + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return Failure("invalid_request", "请求参数无法编码", ExitUsage)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return Failure("invalid_request", "请求构造失败", ExitUsage)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent())
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if token != "" {
		req.Header.Set("X-XPC-CLI-Token", token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var nerr net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &nerr) && nerr.Timeout()) {
			return &Error{Code: "request_timeout", Message: "请求超时，请稍后重试", Retryable: true, Exit: ExitRetryable}
		}
		if errors.Is(err, context.Canceled) {
			return &Error{Code: "request_canceled", Message: "请求已取消", Exit: ExitGeneral}
		}
		return &Error{Code: "network_error", Message: "无法连接新片场服务，请检查网络", Retryable: true, Exit: ExitRetryable}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return &Error{Code: "network_error", Message: "读取响应失败", Retryable: true, Exit: ExitRetryable}
	}
	var env envelope
	decodeErr := json.Unmarshal(raw, &env)
	if decodeErr != nil || (!env.OK && env.Error == nil) {
		// 网关 404、WAF 403 等非 CLI 协议响应；不回显正文。
		e := &Error{Code: "unexpected_response", Message: fmt.Sprintf("服务返回了非预期响应（HTTP %d）", resp.StatusCode), HTTPStatus: resp.StatusCode, Exit: ExitGeneral}
		if resp.StatusCode == http.StatusNotFound {
			e.Code, e.Message = "cli_unavailable", "服务端尚未开放 CLI 接口"
		}
		if resp.StatusCode >= 500 {
			e.Retryable, e.Exit = true, ExitRetryable
		}
		if DebugResponses {
			e.Message += fmt.Sprintf(" [debug path=%s decode=%v]", path, decodeErr)
		}
		return e
	}
	if !env.OK {
		e := env.Error
		e.HTTPStatus = resp.StatusCode
		e.Exit = exitFor(resp.StatusCode, e)
		return e
	}
	if out != nil && len(env.Data) > 0 {
		if err = json.Unmarshal(env.Data, out); err != nil {
			return Failure("invalid_response", "响应格式不符合协议", ExitGeneral)
		}
	}
	return nil
}

func exitFor(status int, e *Error) int {
	switch {
	case e.Code == "write_outcome_unknown":
		return ExitGeneral
	case status == http.StatusUnauthorized:
		return ExitAuth
	case status == http.StatusForbidden:
		return ExitForbidden
	case e.Retryable || status >= 500:
		return ExitRetryable
	case status == http.StatusBadRequest:
		return ExitUsage
	default:
		return ExitGeneral
	}
}

// AsError 把任意错误转为 *Error；nil 返回 nil。
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Code: "local_error", Message: err.Error(), Exit: ExitGeneral}
}
