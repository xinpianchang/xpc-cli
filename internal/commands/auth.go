package commands

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"
	"github.com/spf13/cobra"

	"github.com/xinpianchang/xpc-cli/internal/client"
)

// AllScopes 是 CLI 默认申请的全部 scope；授权页上读权限默认勾选，写、删除、下载默认不勾。
var AllScopes = []string{
	"user.info", "profile.read", "works.read", "works.text.read", "notes.read", "muse.read", "albums.read", "favorites.read", "activity.read",
	"profile.write", "works.write", "notes.write", "muse.write", "albums.write", "favfolders.write", "content.delete", "works.download",
}

// LoginView 是 auth login 的输出。
type LoginView struct {
	Status            string   `json:"status"` // pending / success
	VerificationURL   string   `json:"verification_url,omitempty"`
	UserCode          string   `json:"user_code,omitempty"`
	QRImagePath       string   `json:"qr_image_path,omitempty"`
	ExpiresAt         string   `json:"expires_at,omitempty"`
	RetryAfterSeconds int      `json:"retry_after_seconds,omitempty"`
	UserID            uint64   `json:"user_id,omitempty"`
	Username          string   `json:"username,omitempty"`
	Scopes            []string `json:"scopes,omitempty"`
	Reused            bool     `json:"reused,omitempty"`
}

// StatusView 是 auth status 的输出；只读本机，不联网。
type StatusView struct {
	LoggedIn          bool     `json:"logged_in"`
	CredentialStatus  string   `json:"credential_status"` // valid / access_expired / expired / missing
	Server            string   `json:"server"`
	UserID            uint64   `json:"user_id,omitempty"`
	Username          string   `json:"username,omitempty"`
	DeviceID          string   `json:"device_id,omitempty"`
	GrantedScopes     []string `json:"granted_scopes,omitempty"`
	MissingScopes     []string `json:"missing_scopes,omitempty"`
	AccessExpiresAt   string   `json:"access_expires_at,omitempty"`
	RefreshExpiresAt  string   `json:"refresh_expires_at,omitempty"`
	PendingLogin      bool     `json:"pending_login"`
	CredentialBackend string   `json:"credential_backend"`
}

func ts(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).In(time.FixedZone("Asia/Shanghai", 8*3600)).Format(time.RFC3339)
}

func missingScopes(granted []string) []string {
	set := map[string]bool{}
	for _, s := range granted {
		set[s] = true
	}
	var out []string
	for _, s := range AllScopes {
		if !set[s] {
			out = append(out, s)
		}
	}
	return out
}

func authCommand(a *App) *cobra.Command {
	auth := &cobra.Command{Use: "auth", Short: "登录、授权状态与退出"}

	var begin, complete, force bool
	login := &cobra.Command{
		Use:   "login",
		Short: "网页扫码授权登录。终端会话会等待确认；Agent 用 --begin / --complete 分两步",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if begin && complete {
				return client.Failure("invalid_flags", "--begin 与 --complete 不能同时使用", client.ExitUsage)
			}
			view, err := a.login(cmd.Context(), begin, complete, force)
			if err != nil {
				return err
			}
			return a.emit(view)
		},
	}
	login.Flags().BoolVar(&begin, "begin", false, "发起或复用待确认授权，立即返回二维码和链接，不阻塞")
	login.Flags().BoolVar(&begin, "no-wait", false, "--begin 的别名")
	login.Flags().BoolVar(&complete, "complete", false, "检查待确认授权一次；用户在网页确认后才会成功")
	login.Flags().BoolVar(&force, "force", false, "忽略已有登录态，重新授权")

	status := &cobra.Command{
		Use:   "status",
		Short: "查看本机登录状态（不联网、不续期）",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			view, err := a.status()
			if err != nil {
				return err
			}
			return a.emit(view)
		},
	}

	var localOnly bool
	logout := &cobra.Command{
		Use:   "logout",
		Short: "退出：撤销当前设备并删除本机凭据",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			view, err := a.logout(cmd.Context(), localOnly)
			if err != nil {
				return err
			}
			return a.emit(view)
		},
	}
	logout.Flags().BoolVar(&localOnly, "local-only", false, "只删除本机凭据，不联网撤销")

	devices := &cobra.Command{Use: "devices", Short: "列出已授权的 CLI 设备", Args: noArgs, RunE: func(cmd *cobra.Command, args []string) error {
		view, err := a.authDevices(cmd.Context())
		if err != nil {
			return err
		}
		return a.emit(view)
	}}
	var deviceID string
	revoke := &cobra.Command{Use: "revoke-device", Short: "撤销一台已授权的设备", Args: noArgs, RunE: func(cmd *cobra.Command, args []string) error {
		if deviceID == "" {
			return client.Failure("invalid_argument", "需要 --device-id（先用 xpc auth devices 查看）", client.ExitUsage)
		}
		view, err := a.revokeDevice(cmd.Context(), deviceID)
		if err != nil {
			return err
		}
		return a.emit(view)
	}}
	revoke.Flags().StringVar(&deviceID, "device-id", "", "设备 ID")
	auth.AddCommand(login, status, devices, revoke, logout)
	return auth
}

func (a *App) login(ctx context.Context, begin, complete, force bool) (*LoginView, error) {
	s, err := a.session()
	if err != nil {
		return nil, err
	}
	server := s.Client.Base
	if !complete && !force {
		if cred, found, lerr := s.Load(); lerr == nil && found && cred.RefreshExpiresAt > a.now().Unix() && len(missingScopes(cred.Scopes)) == 0 {
			return &LoginView{Status: "success", Reused: true, UserID: cred.UserID, Username: cred.Username, Scopes: cred.Scopes}, nil
		}
	}
	pending, hasPending, err := client.LoadJSON[client.PendingLogin](s.Secrets, client.PendingKey(server))
	if err != nil {
		return nil, err
	}
	if hasPending && (pending.Server != server || pending.ExpiresAt <= a.now().Unix()) {
		_ = s.Secrets.Delete(client.PendingKey(server))
		hasPending = false
	}
	if complete {
		if !hasPending {
			return nil, client.Failure("no_pending_login", "没有待确认的登录，或二维码已过期；请运行 xpc auth login --begin", client.ExitAuth)
		}
		return a.claimOnce(ctx, s, pending)
	}
	if !hasPending || force {
		if pending, err = a.startSession(ctx, s); err != nil {
			return nil, err
		}
	}
	view := pendingView(pending)
	if begin {
		return view, nil
	}
	// 人类终端：打印提示到 stderr，阻塞轮询到确认或过期。
	a.printLoginHint(pending)
	for {
		wait := time.Duration(pending.Interval) * time.Second
		select {
		case <-ctx.Done():
			return nil, client.Failure("request_canceled", "已取消；可稍后用 xpc auth login --complete 继续", client.ExitGeneral)
		case <-time.After(wait):
		}
		got, cerr := a.claimOnce(ctx, s, pending)
		if cerr == nil {
			return got, nil
		}
		e := client.AsError(cerr)
		switch e.Code {
		case "authorization_pending":
			continue
		case "slow_down":
			pending.Interval += 5
			continue
		default:
			return nil, cerr
		}
	}
}

func pendingView(p client.PendingLogin) *LoginView {
	return &LoginView{
		Status: "pending", VerificationURL: p.VerificationURL, UserCode: p.UserCode, QRImagePath: p.QRImagePath,
		ExpiresAt: ts(p.ExpiresAt), RetryAfterSeconds: p.Interval,
	}
}

func (a *App) printLoginHint(p client.PendingLogin) {
	terminalPrintf(a.Err, "请用浏览器打开下面的链接（或用手机扫描二维码），登录新片场后输入验证码 %s 并确认授权：\n%s\n", p.UserCode, p.VerificationURL)
	if p.QRImagePath != "" {
		terminalPrintf(a.Err, "二维码图片：%s\n", p.QRImagePath)
	}
	if q, err := qrcode.New(p.VerificationURL, qrcode.Medium); err == nil {
		terminalPrintf(a.Err, "%s\n", q.ToSmallString(false))
	}
	if a.OpenURL != nil {
		_ = a.OpenURL(p.VerificationURL)
	}
}

type deviceSessionCreated struct {
	SessionID       string `json:"session_id"`
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresAt       int64  `json:"expires_at"`
	Interval        int    `json:"interval"`
}

func (a *App) startSession(ctx context.Context, s *client.Session) (client.PendingLogin, error) {
	var created deviceSessionCreated
	body := map[string]interface{}{"client_agent": detectAgent(), "client_name": "新片场 CLI " + Version, "scopes": AllScopes}
	if err := s.Client.Do(ctx, "POST", "/auth/device-sessions", nil, body, "", &created); err != nil {
		return client.PendingLogin{}, err
	}
	if created.DeviceCode == "" || created.VerificationURL == "" {
		return client.PendingLogin{}, client.Failure("invalid_response", "授权会话响应不完整", client.ExitGeneral)
	}
	// 授权链接必须与服务地址同源，防止被引导到第三方页面。
	if !sameOrigin(created.VerificationURL, s.Client.Base) {
		return client.PendingLogin{}, client.Failure("invalid_response", "授权链接与服务地址不一致，已拒绝", client.ExitGeneral)
	}
	if created.Interval < 1 {
		created.Interval = 5
	}
	p := client.PendingLogin{
		Server: s.Client.Base, SessionID: created.SessionID, DeviceCode: created.DeviceCode, UserCode: created.UserCode,
		VerificationURL: created.VerificationURL, ExpiresAt: created.ExpiresAt, Interval: created.Interval,
	}
	if dir, err := a.stateDir(); err == nil {
		qrDir := filepath.Join(dir, "login")
		if err = os.MkdirAll(qrDir, 0o700); err == nil {
			if png, qerr := qrcode.Encode(created.VerificationURL, qrcode.Medium, 320); qerr == nil {
				path := filepath.Join(qrDir, "login-"+qrSessionPrefix(created.SessionID)+".png")
				if os.WriteFile(path, png, 0o600) == nil {
					p.QRImagePath = path
				}
			}
		}
	}
	if err := client.SaveJSON(s.Secrets, client.PendingKey(s.Client.Base), p); err != nil {
		return client.PendingLogin{}, err
	}
	return p, nil
}

func (a *App) claimOnce(ctx context.Context, s *client.Session, p client.PendingLogin) (*LoginView, error) {
	var pair client.TokenPair
	err := s.Client.Do(ctx, "POST", "/auth/token", nil, map[string]string{"device_code": p.DeviceCode, "client_agent": detectAgent()}, "", &pair)
	if err != nil {
		e := client.AsError(err)
		switch e.Code {
		case "authorization_pending", "slow_down":
			return nil, err
		case "access_denied", "expired_token", "invalid_grant", "cli_access_denied":
			_ = s.Secrets.Delete(client.PendingKey(s.Client.Base))
			removeQR(p.QRImagePath)
		}
		return nil, err
	}
	if pair.AccessToken == "" || pair.RefreshToken == "" || pair.User.ID == 0 {
		return nil, client.Failure("invalid_response", "授权响应不完整", client.ExitGeneral)
	}
	cred := client.FromPair(s.Client.Base, pair)
	if err = client.SaveJSON(s.Secrets, client.CredentialKey(s.Client.Base), cred); err != nil {
		return nil, err
	}
	_ = s.Secrets.Delete(client.PendingKey(s.Client.Base))
	removeQR(p.QRImagePath)
	sort.Strings(cred.Scopes)
	return &LoginView{Status: "success", UserID: cred.UserID, Username: cred.Username, Scopes: cred.Scopes}, nil
}

func removeQR(path string) {
	if path != "" {
		_ = os.Remove(path)
	}
}

func qrSessionPrefix(sessionID string) string {
	clean := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return -1
	}, sessionID)
	if len(clean) > 8 {
		return clean[:8]
	}
	if clean == "" {
		return "session"
	}
	return clean
}

func (a *App) status() (*StatusView, error) {
	s, err := a.session()
	if err != nil {
		return nil, err
	}
	view := &StatusView{Server: s.Client.Base, CredentialStatus: "missing", CredentialBackend: s.Secrets.Backend()}
	_, view.PendingLogin, _ = client.LoadJSON[client.PendingLogin](s.Secrets, client.PendingKey(s.Client.Base))
	cred, found, err := s.Load()
	if err != nil {
		return nil, err
	}
	if !found {
		return view, nil
	}
	now := a.now().Unix()
	view.UserID, view.Username, view.DeviceID = cred.UserID, cred.Username, cred.DeviceID
	view.GrantedScopes = cred.Scopes
	view.MissingScopes = missingScopes(cred.Scopes)
	view.AccessExpiresAt, view.RefreshExpiresAt = ts(cred.AccessExpiresAt), ts(cred.RefreshExpiresAt)
	switch {
	case cred.RefreshExpiresAt <= now:
		view.CredentialStatus = "expired"
	case cred.AccessExpiresAt <= now:
		view.CredentialStatus, view.LoggedIn = "access_expired", true // 业务命令会自动续期
	default:
		view.CredentialStatus, view.LoggedIn = "valid", true
	}
	return view, nil
}

// LogoutView 是 auth logout 的输出。
type LogoutView struct {
	LoggedOut     bool `json:"logged_out"`
	RemoteRevoked bool `json:"remote_revoked"`
}

func (a *App) logout(ctx context.Context, localOnly bool) (*LogoutView, error) {
	s, err := a.session()
	if err != nil {
		return nil, err
	}
	view := &LogoutView{LoggedOut: true}
	cred, found, _ := s.Load()
	if found && !localOnly {
		rerr := s.Client.Do(ctx, "POST", "/auth/logout", nil, nil, cred.AccessToken, nil)
		if rerr == nil {
			view.RemoteRevoked = true
		} else if e := client.AsError(rerr); e.Code == "auth_required" || e.Code == "token_expired" {
			// 令牌已失效：先续期再撤销，确保远端设备一并失效。
			if fresh, ferr := s.ForceRefresh(ctx, cred.AccessToken); ferr == nil {
				view.RemoteRevoked = s.Client.Do(ctx, "POST", "/auth/logout", nil, nil, fresh.AccessToken, nil) == nil
			}
		} else if e.Retryable {
			// 网络失败时保留凭据，避免远端设备仍有效而本机已无法撤销。
			return nil, &client.Error{Code: "logout_failed", Message: "无法连接服务撤销设备，本机凭据已保留；可稍后重试或使用 --local-only", Retryable: true, Exit: client.ExitRetryable}
		}
	}
	if err = s.Secrets.Delete(client.CredentialKey(s.Client.Base)); err != nil {
		return nil, client.Failure("credential_unavailable", "无法删除本机凭据", client.ExitAuth)
	}
	if p, ok, _ := client.LoadJSON[client.PendingLogin](s.Secrets, client.PendingKey(s.Client.Base)); ok {
		removeQR(p.QRImagePath)
	}
	_ = s.Secrets.Delete(client.PendingKey(s.Client.Base))
	return view, nil
}

// DeviceView 是 auth devices 的输出。
type DeviceView struct {
	Items []map[string]interface{} `json:"items"`
	Total int                      `json:"total"`
}

func (a *App) authDevices(ctx context.Context) (*DeviceView, error) {
	s, err := a.session()
	if err != nil {
		return nil, err
	}
	m, err := s.RawCall(ctx, client.Request{Method: "GET", Path: "/auth/devices"})
	if err != nil {
		return nil, err
	}
	v := &DeviceView{}
	if items, ok := m["items"].([]interface{}); ok {
		for _, it := range items {
			if mm, ok := it.(map[string]interface{}); ok {
				v.Items = append(v.Items, mm)
			}
		}
	}
	if n, ok := m["total"].(float64); ok {
		v.Total = int(n)
	}
	return v, nil
}

func (a *App) revokeDevice(ctx context.Context, deviceID string) (map[string]interface{}, error) {
	s, err := a.session()
	if err != nil {
		return nil, err
	}
	return s.RawCall(ctx, client.Request{Method: "POST", Path: "/auth/devices/" + deviceID + "/revoke", Confirm: true, IdempotencyKey: newIdempotencyKey()})
}

// detectAgent 只上传宿主名称，用于授权页展示“发起来源”，不作为身份依据。
func detectAgent() string {
	if v := os.Getenv("XPC_CLI_AGENT"); v != "" {
		return v
	}
	switch {
	case os.Getenv("CLAUDECODE") == "1":
		return "claude-code"
	case os.Getenv("CODEX_THREAD_ID") != "" || os.Getenv("CODEX_SESSION_ID") != "":
		return "codex"
	default:
		return "terminal"
	}
}
