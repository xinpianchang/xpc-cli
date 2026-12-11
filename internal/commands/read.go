package commands

// 命令组注册、上传、下载。业务命令定义在 table.go。

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/xinpianchang/xpc-cli/internal/client"
)

// terminalPrintf 去掉控制字符后写到终端，防止服务端内容注入 ANSI 转义序列。
func terminalPrintf(w io.Writer, format string, args ...interface{}) {
	s := fmt.Sprintf(format, args...)
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	_, _ = io.WriteString(w, s)
}

func sameOrigin(raw, base string) bool {
	u, err1 := url.Parse(raw)
	b, err2 := url.Parse(base)
	return err1 == nil && err2 == nil && u.Scheme == b.Scheme && strings.EqualFold(u.Host, b.Host)
}

var errUnsafeRedirect = errors.New("unsafe download redirect")

func checkHTTPSRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("%w: stopped after 10 redirects", errUnsafeRedirect)
	}
	if req.URL.Scheme != "https" {
		return fmt.Errorf("%w: refused non-https redirect", errUnsafeRedirect)
	}
	return nil
}

func isSensitiveHeader(name string) bool {
	k := strings.ToLower(strings.TrimSpace(name))
	for _, needle := range []string{"authorization", "cookie", "token", "secret", "signature", "credential", "api-key", "apikey", "auth"} {
		if strings.Contains(k, needle) {
			return true
		}
	}
	return false
}

func redactHeaders(h http.Header) []string {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if isSensitiveHeader(k) {
			out = append(out, k+"=<redacted>")
		} else {
			out = append(out, k+"="+strings.Join(h[k], ","))
		}
	}
	return out
}

func jsonUnmarshal(raw string, v interface{}) error { return json.Unmarshal([]byte(raw), v) }

func parseInt(raw string) (int64, error) { return strconv.ParseInt(strings.TrimSpace(raw), 10, 64) }

func newIdempotencyKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "xpc-" + hex.EncodeToString(b)
}

// groupCommands 按 Groups 顺序注册 table.go 里的全部业务命令。
func (a *App) groupCommands() []*cobra.Command {
	out := []*cobra.Command{}
	for _, g := range Groups {
		if g.Name == "auth" || g.Name == "self" {
			continue
		}
		grp := &cobra.Command{Use: g.Name, Short: g.Short}
		for _, c := range AllCommands {
			if c.Group == g.Name {
				grp.AddCommand(a.buildCommand(c))
			}
		}
		if g.Name == "upload" {
			grp.AddCommand(a.uploadVideoCommand(), a.uploadImageCommand())
		}
		if g.Name == "download" {
			grp.AddCommand(a.webURLCommand())
		}
		if g.Name == "profile" {
			grp.AddCommand(a.regionsCommand())
		}
		if grp.HasSubCommands() {
			out = append(out, grp)
		}
	}
	return out
}

// webURLCommand：他人作品不下载，只给网页地址。
func (a *App) webURLCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "web-url <作品ID>",
		Short: "他人作品不提供下载：返回作品网页地址，请在网页按会员权益下载",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return client.Failure("invalid_argument", "需要作品 ID", client.ExitUsage)
			}
			id := strings.TrimPrefix(strings.TrimSpace(args[0]), "a")
			if _, err := strconv.ParseUint(id, 10, 64); err != nil {
				return client.Failure("invalid_argument", "作品 ID 必须是数字（可带 a 前缀）", client.ExitUsage)
			}
			return a.emit(map[string]string{
				"web_url": WebBaseURL + "/a" + id,
				"message": "CLI 不下载他人作品，请打开网页按会员权益下载",
			})
		},
	}
}

// WebBaseURL 是新片场主站网页地址，可通过 -ldflags 覆盖。
var WebBaseURL = "https://www.xinpianchang.com"

// downloadWork 取本人作品的原片地址并保存到本机，不打印地址。
func (a *App) downloadWork(cmd *cobra.Command, s *client.Session, path, out, quality string) error {
	id := strings.Split(strings.TrimPrefix(path, "/downloads/works/"), "/")[0]
	apiReq := client.Request{Method: "GET", Path: path}
	if quality != "" {
		apiReq.Path = path + "/transcode"
		apiReq.Query = url.Values{"quality": {quality}}
	}
	m, err := s.RawCall(cmd.Context(), apiReq)
	if err != nil {
		// 不是本人作品（或不存在）：CLI 不下载他人作品，直接给出网页地址让用户在网页按会员权益下载。
		if e, ok := err.(*client.Error); ok && (e.Code == "not_found" || e.Code == "not_owner") {
			e.Message = "CLI 只能下载你自己上传的作品。如果这是他人作品，请打开网页按会员权益下载：" + WebBaseURL + "/a" + id
			e.WebURL = WebBaseURL + "/a" + id
			return e
		}
		return err
	}
	fileURL, _ := m["url"].(string)
	if fileURL == "" {
		return client.Failure("download_unavailable", "服务端没有返回文件地址", client.ExitGeneral)
	}
	u, err := url.Parse(fileURL)
	if err != nil || u.Scheme != "https" {
		return client.Failure("download_unavailable", "文件地址不是 HTTPS，已拒绝", client.ExitGeneral)
	}
	name := filepath.Base(u.Path)
	if fn, _ := m["file_name"].(string); fn != "" && !strings.ContainsAny(fn, "/\\") {
		name = fn
	}
	if name == "" || name == "/" || name == "." {
		name = "a" + id + ".mp4"
	}
	dest := name
	if out != "" {
		if st, e := os.Stat(out); e == nil && st.IsDir() {
			dest = filepath.Join(out, name)
		} else {
			dest = out
		}
	}
	if _, e := os.Stat(dest); e == nil {
		return client.Failure("file_exists", "目标文件已存在，不覆盖："+dest, client.ExitUsage)
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), 2*time.Hour)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", fileURL, nil)
	req.Header.Set("User-Agent", client.UserAgent())
	resp, err := (&http.Client{CheckRedirect: checkHTTPSRedirect}).Do(req)
	if err != nil {
		if errors.Is(err, errUnsafeRedirect) {
			return client.Failure("download_unavailable", "下载重定向不符合安全策略，已拒绝", client.ExitGeneral)
		}
		return &client.Error{Code: "network_error", Message: "下载失败，请稍后重试", Retryable: true, Exit: client.ExitRetryable}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &client.Error{Code: "download_failed", Message: "下载失败（HTTP " + strconv.Itoa(resp.StatusCode) + "）", Exit: client.ExitGeneral}
	}
	tmp := dest + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return client.Failure("local_error", "无法写入 "+tmp, client.ExitGeneral)
	}
	n, err := io.Copy(f, resp.Body)
	f.Close()
	if err != nil {
		_ = os.Remove(tmp)
		return &client.Error{Code: "network_error", Message: "下载中断", Retryable: true, Exit: client.ExitRetryable}
	}
	if err = os.Rename(tmp, dest); err != nil {
		return client.Failure("local_error", "无法保存文件", client.ExitGeneral)
	}
	abs, _ := filepath.Abs(dest)
	res := map[string]interface{}{"saved_to": abs, "bytes": n, "work_id": id}
	if q, _ := m["quality"].(string); q != "" {
		res["quality"] = q
	} else {
		res["quality"] = "origin"
	}
	return a.emit(res)
}

// ---------- 上传 ----------

func detectMime(path string, head []byte) string {
	if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); t != "" {
		return strings.Split(t, ";")[0]
	}
	return strings.Split(http.DetectContentType(head), ";")[0]
}

type uploadParam struct {
	UploadURL  string                 `json:"uploadUrl"`
	Header     map[string]interface{} `json:"header"`
	Body       map[string]interface{} `json:"body"`
	Size       int64                  `json:"size"`
	Offset     int64                  `json:"offset"`
	PartNumber int64                  `json:"partNumber"`
}

type prepareResult struct {
	UploadNo      string        `json:"uploadNo"`
	RequestMethod string        `json:"requestMethod"`
	IsSlice       bool          `json:"isSlice"`
	IsFormUpload  bool          `json:"isFormUpload"`
	FileKey       string        `json:"fileKey"`
	ImageURL      string        `json:"imageUrl"`
	UploadParams  []uploadParam `json:"uploadParams"`
	Complete      struct {
		Headers []string `json:"headers"`
		Body    bool     `json:"body"`
	} `json:"complete"`
}

func decodeInto(v interface{}, out interface{}) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// putPart 上传一个分片（或整个文件）到对象存储，返回需要回传给服务端的响应头和正文。
func putPart(ctx context.Context, f *os.File, fileName, fileMime string, pr prepareResult, p uploadParam, whole int64) (map[string]string, string, error) {
	size, offset := p.Size, p.Offset
	if !pr.IsSlice {
		size, offset = whole, 0
	}
	section := io.NewSectionReader(f, offset, size)
	var body io.Reader = section
	contentType := ""
	if pr.IsFormUpload {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		if pr.FileKey != "" {
			_ = w.WriteField("key", pr.FileKey)
		}
		for k, v := range p.Body {
			_ = w.WriteField(k, fmt.Sprint(v))
		}
		fw, _ := w.CreateFormFile("file", fileName)
		if _, err := io.Copy(fw, section); err != nil {
			return nil, "", err
		}
		_ = w.Close()
		body, contentType = &buf, w.FormDataContentType()
	}
	method := pr.RequestMethod
	if method == "" {
		method = "PUT"
	}
	req, err := http.NewRequestWithContext(ctx, method, p.UploadURL, body)
	if err != nil {
		return nil, "", err
	}
	if !pr.IsFormUpload {
		req.ContentLength = size
	}
	for k, v := range p.Header {
		req.Header.Set(k, fmt.Sprint(v))
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	} else if req.Header.Get("Content-Type") == "" && fileMime != "" {
		// 与浏览器一致：PUT 文件时带上 prepare 时声明的 MIME，OSS 签名绑定了它。
		req.Header.Set("Content-Type", fileMime)
	}
	resp, err := (&http.Client{Timeout: 30 * time.Minute}).Do(req)
	if err != nil {
		if os.Getenv("XPC_CLI_DEBUG") != "" {
			fmt.Fprintf(os.Stderr, "[debug] upload %s %s → %v\n", method, req.URL.Host, errors.Unwrap(err))
		}
		return nil, "", errors.New("网络错误")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		if os.Getenv("XPC_CLI_DEBUG") != "" {
			fmt.Fprintf(os.Stderr, "[debug] upload %s %s form=%v headers=%v → HTTP %d: %.400s\n", method, req.URL.Host, pr.IsFormUpload, redactHeaders(req.Header), resp.StatusCode, raw)
		}
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	hdr := map[string]string{}
	for _, h := range pr.Complete.Headers {
		hdr[h] = resp.Header.Get(h)
	}
	text := ""
	if pr.Complete.Body {
		text = string(raw)
	}
	return hdr, text, nil
}

func (a *App) uploadVideoCommand() *cobra.Command {
	var operate string
	var yes bool
	cmd := &cobra.Command{
		Use:   "video <文件>",
		Short: "上传视频，返回 upload_no 供 works publish / notes publish 使用",
		Example: "xpc upload video ./film.mp4 --for public --yes\n" +
			"xpc upload video ./sample.mp4 --for private --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return client.Failure("invalid_argument", "需要一个本地视频文件路径", client.ExitUsage)
			}
			ops := map[string]string{"public": "publicCreate", "private": "privateCreate", "note": "noteCreate"}
			op, ok := ops[operate]
			if !ok {
				return client.Failure("invalid_argument", "--for 只能是 public / private / note", client.ExitUsage)
			}
			if !yes {
				return client.Failure("confirmation_required", "上传会占用你的上传次数和空间；向用户确认后加 --yes", client.ExitUsage)
			}
			f, err := os.Open(args[0])
			if err != nil {
				return client.Failure("invalid_argument", "无法打开文件："+args[0], client.ExitUsage)
			}
			defer f.Close()
			st, _ := f.Stat()
			head := make([]byte, 512)
			n, _ := f.Read(head)
			mt := detectMime(args[0], head[:n])
			if !strings.HasPrefix(mt, "video/") {
				return client.Failure("invalid_argument", "不是视频文件（"+mt+"）", client.ExitUsage)
			}
			s, err := a.session()
			if err != nil {
				return err
			}
			name := filepath.Base(args[0])
			prep, err := s.Call(cmd.Context(), client.Request{Method: "POST", Path: "/upload/prepare", Confirm: true, IdempotencyKey: newIdempotencyKey(),
				Body: map[string]interface{}{"fileSize": st.Size(), "fileMimeType": mt, "fileName": name, "operateType": op}})
			if err != nil {
				return err
			}
			var pr prepareResult
			if err = decodeInto(prep, &pr); err != nil || pr.UploadNo == "" || len(pr.UploadParams) == 0 {
				return client.Failure("invalid_response", "上传准备响应不完整", client.ExitGeneral)
			}
			parts := pr.UploadParams
			if !pr.IsSlice {
				parts = parts[:1]
			}
			complete := make([]map[string]interface{}, 0, len(parts))
			for i, p := range parts {
				terminalPrintf(a.Err, "上传 %d/%d …\n", i+1, len(parts))
				hdr, text, perr := putPart(cmd.Context(), f, name, mt, pr, p, st.Size())
				if perr != nil {
					return &client.Error{Code: "upload_failed", Message: "分片上传失败（" + perr.Error() + "），可重新运行本命令", Retryable: true, Exit: client.ExitRetryable}
				}
				item := map[string]interface{}{"headers": hdr}
				if pr.Complete.Body {
					item["body"] = text
				}
				if pr.IsSlice {
					item["partNumber"] = p.PartNumber
				}
				complete = append(complete, item)
			}
			body := map[string]interface{}{"uploadNo": pr.UploadNo, "fileName": name, "operateType": op, "isSubmit": false}
			if len(pr.Complete.Headers) > 0 || pr.Complete.Body {
				body["complete"] = complete
			}
			if _, err = s.Call(cmd.Context(), client.Request{Method: "POST", Path: "/upload/complete", Confirm: true, IdempotencyKey: newIdempotencyKey(), Body: body}); err != nil {
				return err
			}
			next := "xpc works publish --upload-no " + pr.UploadNo + " --type selfhost --title ... --yes"
			switch operate {
			case "note":
				next = "xpc notes publish --title ... --video-upload-no " + pr.UploadNo + " --yes"
			case "private":
				next = "xpc works publish --upload-no " + pr.UploadNo + " --type selfhost --title ... --is-private --allow-comment --allow-download-type only_self --yes"
			}
			return a.emit(map[string]interface{}{"upload_no": pr.UploadNo, "file_name": name, "bytes": st.Size(), "for": operate, "next": next})
		},
	}
	cmd.Flags().StringVar(&operate, "for", "public", "用途：public 公开作品 / private 私密视频 / note 手记视频")
	cmd.Flags().BoolVar(&yes, "yes", false, "确认上传")
	return cmd
}

func (a *App) uploadImageCommand() *cobra.Command {
	var business string
	var yes bool
	cmd := &cobra.Command{
		Use:     "image <文件>",
		Short:   "上传图片（封面、手记图片、专辑封面、头像），返回 image_url",
		Example: "xpc upload image ./cover.jpg --for article --yes\nxpc upload image ./me.jpg --for avatar --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return client.Failure("invalid_argument", "需要一个本地图片文件路径", client.ExitUsage)
			}
			codes := map[string]string{"article": "article", "note": "note", "collection": "collection", "avatar": "passport_avatar"}
			code, ok := codes[business]
			if !ok {
				return client.Failure("invalid_argument", "--for 只能是 article / note / collection / avatar", client.ExitUsage)
			}
			if !yes {
				return client.Failure("confirmation_required", "向用户确认后加 --yes", client.ExitUsage)
			}
			f, err := os.Open(args[0])
			if err != nil {
				return client.Failure("invalid_argument", "无法打开文件："+args[0], client.ExitUsage)
			}
			defer f.Close()
			st, _ := f.Stat()
			head := make([]byte, 512)
			n, _ := f.Read(head)
			mt := detectMime(args[0], head[:n])
			if !strings.HasPrefix(mt, "image/") {
				return client.Failure("invalid_argument", "不是图片文件（"+mt+"）", client.ExitUsage)
			}
			s, err := a.session()
			if err != nil {
				return err
			}
			name := filepath.Base(args[0])
			path, body := "/upload/image/prepare", map[string]interface{}{"fileSize": st.Size(), "fileMimeType": mt, "fileName": name, "businessCode": code}
			if code == "passport_avatar" {
				path = "/profile/avatar/prepare"
				delete(body, "businessCode")
			}
			prep, err := s.Call(cmd.Context(), client.Request{Method: "POST", Path: path, Confirm: true, IdempotencyKey: newIdempotencyKey(), Body: body})
			if err != nil {
				return err
			}
			var pr prepareResult
			if err = decodeInto(prep, &pr); err != nil || pr.ImageURL == "" || len(pr.UploadParams) == 0 {
				return client.Failure("invalid_response", "图片上传准备响应不完整", client.ExitGeneral)
			}
			pr.IsSlice = false
			if _, _, err = putPart(cmd.Context(), f, name, mt, pr, pr.UploadParams[0], st.Size()); err != nil {
				return &client.Error{Code: "upload_failed", Message: "图片上传失败（" + err.Error() + "），可重新运行", Retryable: true, Exit: client.ExitRetryable}
			}
			res := map[string]interface{}{"image_url": pr.ImageURL, "for": business}
			if code == "passport_avatar" {
				res["next"] = "xpc profile update --avatar " + pr.ImageURL + " --yes"
			}
			return a.emit(res)
		},
	}
	cmd.Flags().StringVar(&business, "for", "article", "用途：article / note / collection / avatar")
	cmd.Flags().BoolVar(&yes, "yes", false, "确认上传")
	return cmd
}
