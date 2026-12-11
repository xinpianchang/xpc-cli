package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xinpianchang/xpc-cli/internal/client"
)

type memSecrets struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *memSecrets) Get(k string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[k]
	if !ok {
		return "", client.ErrSecretNotFound
	}
	return v, nil
}
func (s *memSecrets) Set(k, v string) error { s.mu.Lock(); defer s.mu.Unlock(); s.m[k] = v; return nil }
func (s *memSecrets) Delete(k string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, k)
	return nil
}
func (s *memSecrets) Backend() string { return "memory" }

// fakeServer 模拟服务端协议，记录收到的请求头以检查令牌只走 X-XPC-CLI-Token。
type fakeServer struct {
	mu          sync.Mutex
	approved    bool
	access      string
	refresh     string
	accessDead  bool
	revoked     bool
	refreshHits int
	lastPath    string
	lastQuery   string
	lastHeaders map[string]string
	sawCookie   bool
	sawAuthz    bool
	verifyURL   string
}

func (f *fakeServer) handler(t *testing.T) http.Handler {
	writeOK := func(w http.ResponseWriter, v interface{}) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "data": v})
	}
	writeErr := func(w http.ResponseWriter, status int, code string, retry bool) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": map[string]interface{}{"code": code, "message": code, "retryable": retry}})
	}
	pair := func() map[string]interface{} {
		return map[string]interface{}{
			"access_token": f.access, "refresh_token": f.refresh, "device_id": "dev_1",
			"access_expires_at": time.Now().Add(2 * time.Hour).Unix(), "refresh_expires_at": time.Now().Add(30 * 24 * time.Hour).Unix(),
			"scopes": []string{"user.info", "works.read"}, "user": map[string]interface{}{"id": 42, "username": "me"},
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.lastPath = r.URL.Path
		f.lastQuery = r.URL.RawQuery
		f.lastHeaders = map[string]string{}
		for k := range r.Header {
			f.lastHeaders[k] = r.Header.Get(k)
		}
		if r.Header.Get("Cookie") != "" {
			f.sawCookie = true
		}
		if r.Header.Get("Authorization") != "" {
			f.sawAuthz = true
		}
		if !strings.HasPrefix(r.UserAgent(), "xpc-cli/") {
			t.Errorf("unexpected UA %q", r.UserAgent())
		}
		switch r.URL.Path {
		case "/v2/cli/v1/auth/device-sessions":
			writeOK(w, map[string]interface{}{"session_id": "0123456789abcdef0123456789abcdef", "device_code": "dc_secret_dc_secret_dc_secret", "user_code": "BCDF-GHJK", "verification_url": f.verifyURL, "expires_at": time.Now().Add(10 * time.Minute).Unix(), "interval": 1})
		case "/v2/cli/v1/auth/token":
			if !f.approved {
				writeErr(w, 428, "authorization_pending", true)
				return
			}
			f.access, f.refresh = "xpcat_A1", "xpcrt_R1"
			writeOK(w, pair())
		case "/v2/cli/v1/auth/refresh":
			f.refreshHits++
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if f.revoked || body["refresh_token"] != f.refresh {
				writeErr(w, 401, "auth_required", false)
				return
			}
			f.access, f.refresh, f.accessDead = "xpcat_A2", "xpcrt_R2", false
			writeOK(w, pair())
		case "/v2/cli/v1/auth/logout":
			if r.Header.Get("X-XPC-CLI-Token") != f.access {
				writeErr(w, 401, "auth_required", false)
				return
			}
			f.revoked = true
			writeOK(w, map[string]interface{}{"revoked": true})
		case "/v2/cli/v1/profile":
			if r.Header.Get("X-XPC-Dry-Run") == "1" {
				writeOK(w, map[string]interface{}{"method": r.Method, "path": "/v2/user/info/update"})
				return
			}
			if r.Method != "GET" && r.Header.Get("X-XPC-Confirm") != "yes" {
				writeErr(w, 400, "confirmation_required", false)
				return
			}
			if r.Header.Get("X-XPC-Idempotency-Key") == "" {
				writeErr(w, 400, "idempotency_required", false)
				return
			}
			writeOK(w, map[string]interface{}{"updated": true})
		case "/v2/cli/v1/auth/devices":
			writeOK(w, map[string]interface{}{"items": []map[string]interface{}{{"device_id": "dev_1", "current": true}}, "total": 1})
		case "/v2/cli/v1/works":
			tok := r.Header.Get("X-XPC-CLI-Token")
			if f.revoked || tok != f.access {
				writeErr(w, 401, "auth_required", false)
				return
			}
			if f.accessDead {
				writeErr(w, 401, "token_expired", false)
				return
			}
			writeOK(w, map[string]interface{}{"items": []map[string]interface{}{{"id": 101, "title": "甘南双飞"}}, "has_more": false, "keyword": r.URL.Query().Get("keyword")})
		case "/v2/cli/v1/favorites":
			writeErr(w, 403, "scope_insufficient", false)
		default:
			http.NotFound(w, r)
		}
	})
}

func run(t *testing.T, app *App, args ...string) (int, map[string]interface{}) {
	t.Helper()
	var out bytes.Buffer
	app.Out, app.Err = &out, &bytes.Buffer{}
	code := Run(context.Background(), args, app)
	var env map[string]interface{}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("stdout is not JSON: %q", out.String())
	}
	return code, env
}

func newApp(t *testing.T, srv *httptest.Server) *App {
	return &App{Server: srv.URL, Secrets: &memSecrets{m: map[string]string{}}, StateDir: t.TempDir()}
}

func TestLoginBeginCompleteAndReadFlow(t *testing.T) {
	f := &fakeServer{}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	f.verifyURL = srv.URL + "/v2/cli-authorize?session=x"
	app := newApp(t, srv)

	code, env := run(t, app, "auth", "login", "--begin")
	data, _ := env["data"].(map[string]interface{})
	if code != 0 || data["status"] != "pending" || data["user_code"] != "BCDF-GHJK" || data["qr_image_path"] == "" {
		t.Fatalf("begin: %d %v", code, env)
	}
	if strings.Contains(mustJSON(env), "dc_secret") {
		t.Fatal("device_code must not be printed")
	}
	code, env = run(t, app, "auth", "login", "--complete")
	if code != client.ExitRetryable || env["error"].(map[string]interface{})["code"] != "authorization_pending" {
		t.Fatalf("complete before approve: %d %v", code, env)
	}
	f.approved = true
	code, env = run(t, app, "auth", "login", "--complete")
	if code != 0 || env["data"].(map[string]interface{})["status"] != "success" {
		t.Fatalf("complete: %d %v", code, env)
	}
	if strings.Contains(mustJSON(env), "xpcat_") || strings.Contains(mustJSON(env), "xpcrt_") {
		t.Fatal("tokens must not be printed")
	}
	// 再次 login 复用已有登录态？scope 不全（缺 works.text.read/favorites.read）时应重新发起
	code, env = run(t, app, "auth", "status")
	sd := env["data"].(map[string]interface{})
	if code != 0 || sd["credential_status"] != "valid" || len(sd["missing_scopes"].([]interface{})) != len(AllScopes)-2 {
		t.Fatalf("status: %v", env)
	}

	code, env = run(t, app, "works", "list", "--kw", "甘南")
	if code != 0 || !strings.Contains(f.lastQuery, "kw=%E7%94%98%E5%8D%97") {
		t.Fatalf("search: %d %v query=%s", code, env, f.lastQuery)
	}
	// 写操作：没有 --yes 不执行
	if code, env = run(t, app, "profile", "update", "--nickname", "x"); code != client.ExitUsage || env["error"].(map[string]interface{})["code"] != "confirmation_required" {
		t.Fatalf("confirm: %d %v", code, env)
	}
	// dry-run 不写：只预览
	code, env = run(t, app, "profile", "update", "--nickname", "x", "--dry-run")
	if code != 0 {
		t.Fatalf("dry run: %d %v", code, env)
	}
	// 带 --yes：带确认和幂等键
	if code, env = run(t, app, "profile", "update", "--nickname", "x", "--yes"); code != 0 || f.lastHeaders["X-Xpc-Confirm"] != "yes" || f.lastHeaders["X-Xpc-Idempotency-Key"] == "" {
		t.Fatalf("write: %d %v hdr=%v", code, env, f.lastHeaders)
	}
	// 服务端判定过期 → 自动刷新一次后重试
	f.accessDead = true
	code, env = run(t, app, "works", "list", "--per-page", "5")
	if code != 0 || f.refreshHits != 1 {
		t.Fatalf("auto refresh: %d %v hits=%d", code, env, f.refreshHits)
	}
	code, env = run(t, app, "favorites", "list")
	if code != client.ExitForbidden || env["error"].(map[string]interface{})["code"] != "scope_insufficient" {
		t.Fatalf("scope: %d %v", code, env)
	}
	code, env = run(t, app, "auth", "logout")
	if code != 0 || env["data"].(map[string]interface{})["remote_revoked"] != true {
		t.Fatalf("logout: %d %v", code, env)
	}
	code, env = run(t, app, "works", "list")
	if code != client.ExitAuth {
		t.Fatalf("after logout: %d %v", code, env)
	}
	if f.sawCookie || f.sawAuthz {
		t.Fatal("client must not send Cookie or Authorization")
	}
}

func TestRevokedRefreshClearsLocalCredential(t *testing.T) {
	f := &fakeServer{approved: true}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	f.verifyURL = srv.URL + "/v2/cli-authorize?session=x"
	app := newApp(t, srv)
	run(t, app, "auth", "login", "--begin")
	run(t, app, "auth", "login", "--complete")
	f.revoked, f.accessDead = true, true
	code, env := run(t, app, "works", "list")
	if code != client.ExitAuth {
		t.Fatalf("revoked: %d %v", code, env)
	}
	_, env = run(t, app, "auth", "status")
	if env["data"].(map[string]interface{})["credential_status"] != "missing" {
		t.Fatalf("credential should be cleared: %v", env)
	}
}

func TestRejectsForeignVerificationURL(t *testing.T) {
	f := &fakeServer{verifyURL: "https://evil.example.com/phish"}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	code, env := run(t, newApp(t, srv), "auth", "login", "--begin")
	if code == 0 || env["error"].(map[string]interface{})["code"] != "invalid_response" {
		t.Fatalf("foreign url must be rejected: %d %v", code, env)
	}
}

func TestArgumentValidation(t *testing.T) {
	app := &App{Server: "https://app.xinpianchang.com", Secrets: &memSecrets{m: map[string]string{}}, StateDir: t.TempDir()}
	cases := [][]string{
		{"works", "get"},
		{"works", "get", "abc"},
		{"works", "update", "1"},
		{"notes", "publish"},
		{"profile", "award-add", "--title", "x"},
		{"auth", "login", "--begin", "--complete"},
		{"--output", "table", "auth", "status"},
		{"works", "delete", "1"},
	}
	for _, c := range cases {
		if code, env := run(t, app, c...); code != client.ExitUsage {
			t.Fatalf("%v: want exit 2, got %d %v", c, code, env)
		}
	}
	for _, s := range []string{"http://app.xinpianchang.com", "https://u:p@x.com", "ftp://x"} {
		if _, err := client.NormalizeServer(s); err == nil {
			t.Fatalf("server %q must be rejected", s)
		}
	}
	if s, err := client.NormalizeServer("http://127.0.0.1:8080/v2/cli/v1/"); err != nil || s != "http://127.0.0.1:8080" {
		t.Fatalf("loopback: %q %v", s, err)
	}
}

func TestWAFOrGateway404IsClassified(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"status":404,"message":"Not Found"}`))
	}))
	defer srv.Close()
	code, env := run(t, newApp(t, srv), "auth", "login", "--begin")
	if code == 0 || env["error"].(map[string]interface{})["code"] != "cli_unavailable" {
		t.Fatalf("404: %d %v", code, env)
	}
}

func TestCompareVersion(t *testing.T) {
	if compareVersion("v0.2.0", "0.1.9") != 1 || compareVersion("0.1.0", "0.1.0") != 0 || compareVersion("0.1.0-rc.1", "0.1.1") != -1 {
		t.Fatal("compareVersion")
	}
}

func TestTerminalPrintfStripsEscapes(t *testing.T) {
	var b bytes.Buffer
	terminalPrintf(&b, "%s", "ok\x1b]52;c;evil\x07\n")
	if strings.ContainsRune(b.String(), '\x1b') || strings.ContainsRune(b.String(), '\x07') {
		t.Fatalf("escape leaked: %q", b.String())
	}
}

func mustJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestValidateRegionBody(t *testing.T) {
	ok := []map[string]interface{}{
		{},
		{"locationCountry": "CN", "locationProvince": "130000", "locationCity": "130100"},
		{"locationCountry": "ALB", "locationProvince": "ALB.EL"},
	}
	for _, b := range ok {
		if err := validateRegionBody(b); err != nil {
			t.Fatalf("%v: %v", b, err)
		}
	}
	bad := []map[string]interface{}{
		{"locationCountry": "CN", "locationProvince": "999999"},
		{"locationCountry": "CN", "locationCity": "130100"},
		{"locationCountry": "CN", "locationProvince": "130000", "locationCity": "110100"},
	}
	for _, b := range bad {
		if err := validateRegionBody(b); err == nil {
			t.Fatalf("%v must be rejected", b)
		}
	}
	if m := findRegions("石家庄", "", 5); len(m) != 1 || m[0].Codes["locationCity"] != "130100" {
		t.Fatalf("find %+v", m)
	}
}

func TestQRSessionPrefix(t *testing.T) {
	if got := qrSessionPrefix("0123456789abcdef"); got != "01234567" {
		t.Fatalf("long: %q", got)
	}
	if got := qrSessionPrefix("abc"); got != "abc" {
		t.Fatalf("short: %q", got)
	}
	if got := qrSessionPrefix("../a/b"); got != "ab" {
		t.Fatalf("sanitize: %q", got)
	}
	if got := qrSessionPrefix("///"); got != "session" {
		t.Fatalf("empty fallback: %q", got)
	}
}

func TestCheckHTTPSRedirect(t *testing.T) {
	httpsReq, _ := http.NewRequest("GET", "https://cdn.xinpianchang.com/file.mp4", nil)
	if err := checkHTTPSRedirect(httpsReq, make([]*http.Request, 1)); err != nil {
		t.Fatalf("https redirect should pass: %v", err)
	}
	httpReq, _ := http.NewRequest("GET", "http://cdn.xinpianchang.com/file.mp4", nil)
	if err := checkHTTPSRedirect(httpReq, make([]*http.Request, 1)); err == nil {
		t.Fatal("http redirect must be rejected")
	}
	if err := checkHTTPSRedirect(httpsReq, make([]*http.Request, 10)); err == nil {
		t.Fatal("too many redirects must be rejected")
	}
}

func TestRedactHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("Authorization", "OSS secret:sig")
	h.Set("X-Oss-Security-Token", "sts-token")
	h.Set("Content-Type", "video/mp4")
	got := strings.Join(redactHeaders(h), ";")
	if strings.Contains(got, "secret:sig") || strings.Contains(got, "sts-token") {
		t.Fatalf("sensitive header leaked: %s", got)
	}
	if !strings.Contains(got, "Authorization=<redacted>") || !strings.Contains(got, "Content-Type=video/mp4") {
		t.Fatalf("unexpected redact output: %s", got)
	}
}

func TestDefaultUpdateURLs(t *testing.T) {
	if !strings.HasPrefix(VersionManifestURL, "https://") || !strings.HasPrefix(VersionInstallURL, "https://") {
		t.Fatalf("default update urls must be https: manifest=%q install=%q", VersionManifestURL, VersionInstallURL)
	}
}
