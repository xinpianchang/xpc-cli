package client

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofrs/flock"
	"github.com/zalando/go-keyring"
)

// Secrets 是凭据存储边界。macOS 用 Keychain，Windows 用凭据管理器，Linux 用 Secret Service；
// 设置 XPC_CLI_AUTH_DIR 时改用该目录下的 0600 文件（明文，仅用于沙箱无法访问系统凭据库的场景）。
type Secrets interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
	Backend() string
}

// ErrSecretNotFound 表示凭据不存在。
var ErrSecretNotFound = errors.New("secret not found")

const keyringService = "xpc-cli"

// Keyring 使用系统凭据库。
type Keyring struct{}

func (Keyring) Get(key string) (string, error) {
	v, err := keyring.Get(keyringService, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrSecretNotFound
	}
	return v, err
}
func (Keyring) Set(key, value string) error { return keyring.Set(keyringService, key, value) }
func (Keyring) Delete(key string) error {
	err := keyring.Delete(keyringService, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
func (Keyring) Backend() string { return "keychain" }

// FileSecrets 把凭据写到指定目录，权限 0600。
type FileSecrets struct{ Dir string }

func (f FileSecrets) path(key string) string { return filepath.Join(f.Dir, safeName(key)+".json") }
func (f FileSecrets) Get(key string) (string, error) {
	b, err := os.ReadFile(f.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrSecretNotFound
	}
	return string(b), err
}
func (f FileSecrets) Set(key, value string) error {
	if err := os.MkdirAll(f.Dir, 0o700); err != nil {
		return err
	}
	return writeAtomic(f.path(key), []byte(value), 0o600)
}
func (f FileSecrets) Delete(key string) error {
	err := os.Remove(f.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
func (FileSecrets) Backend() string { return "file" }

func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, s)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// Credentials 是保存在凭据库中的完整登录态。
type Credentials struct {
	Version          int      `json:"version"`
	Server           string   `json:"server"`
	UserID           uint64   `json:"user_id"`
	Username         string   `json:"username"`
	DeviceID         string   `json:"device_id"`
	Scopes           []string `json:"scopes"`
	AccessToken      string   `json:"access_token"`
	RefreshToken     string   `json:"refresh_token"`
	AccessExpiresAt  int64    `json:"access_expires_at"`
	RefreshExpiresAt int64    `json:"refresh_expires_at"`
}

// PendingLogin 是 auth login --begin 之后、--complete 之前的状态，同样只存凭据库。
type PendingLogin struct {
	Server          string `json:"server"`
	SessionID       string `json:"session_id"`
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresAt       int64  `json:"expires_at"`
	Interval        int    `json:"interval"`
	QRImagePath     string `json:"qr_image_path,omitempty"`
}

// TokenPair 是服务端签发结果。
type TokenPair struct {
	AccessToken      string   `json:"access_token"`
	RefreshToken     string   `json:"refresh_token"`
	AccessExpiresAt  int64    `json:"access_expires_at"`
	RefreshExpiresAt int64    `json:"refresh_expires_at"`
	DeviceID         string   `json:"device_id"`
	Scopes           []string `json:"scopes"`
	User             struct {
		ID       uint64 `json:"id"`
		Username string `json:"username"`
		WebURL   string `json:"web_url"`
	} `json:"user"`
}

const credentialVersion = 1

// CredentialKey 以服务地址区分测试/生产登录态。
func CredentialKey(server string) string { return "cred:" + server }

// PendingKey 是待确认登录的存储键。
func PendingKey(server string) string { return "pending:" + server }

// FromPair 把签发结果转为本地凭据。
func FromPair(server string, p TokenPair) Credentials {
	return Credentials{
		Version: credentialVersion, Server: server, UserID: p.User.ID, Username: p.User.Username, DeviceID: p.DeviceID,
		Scopes: p.Scopes, AccessToken: p.AccessToken, RefreshToken: p.RefreshToken,
		AccessExpiresAt: p.AccessExpiresAt, RefreshExpiresAt: p.RefreshExpiresAt,
	}
}

// LoadJSON 读取凭据库中的 JSON；found=false 表示不存在。
func LoadJSON[T any](s Secrets, key string) (T, bool, error) {
	var v T
	raw, err := s.Get(key)
	if errors.Is(err, ErrSecretNotFound) {
		return v, false, nil
	}
	if err != nil {
		return v, false, Failure("credential_unavailable", "无法读取系统凭据库；沙箱中可设置 XPC_CLI_AUTH_DIR", ExitAuth)
	}
	if err = json.Unmarshal([]byte(raw), &v); err != nil {
		return v, false, Failure("credential_invalid", "本机凭据已损坏，请重新登录", ExitAuth)
	}
	return v, true, nil
}

// SaveJSON 整体写入凭据；失败不降级为明文。
func SaveJSON(s Secrets, key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err = s.Set(key, string(raw)); err != nil {
		return Failure("credential_unavailable", "无法写入系统凭据库；沙箱中可设置 XPC_CLI_AUTH_DIR", ExitAuth)
	}
	return nil
}

// Session 为一次命令持有凭据，并在过期前串行续期。
type Session struct {
	Client  *Client
	Secrets Secrets
	LockDir string
	Now     func() time.Time
}

func (s *Session) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Load 读取当前服务地址的凭据。
func (s *Session) Load() (Credentials, bool, error) {
	cred, found, err := LoadJSON[Credentials](s.Secrets, CredentialKey(s.Client.Base))
	if err != nil || !found {
		return cred, found, err
	}
	if cred.Version != credentialVersion || cred.Server != s.Client.Base {
		return cred, false, Failure("credential_binding_mismatch", "本机凭据与当前服务地址不匹配，请重新登录", ExitAuth)
	}
	return cred, true, nil
}

func (s *Session) lock(ctx context.Context) (func(), error) {
	if err := os.MkdirAll(s.LockDir, 0o700); err != nil {
		return nil, err
	}
	l := flock.New(filepath.Join(s.LockDir, "credential-"+safeName(s.Client.Base)+".lock"))
	ok, err := l.TryLockContext(ctx, 100*time.Millisecond)
	if err != nil || !ok {
		return nil, Failure("lock_failed", "无法获取本机凭据锁", ExitGeneral)
	}
	return func() { _ = l.Unlock() }, nil
}

// Access 返回可用的访问令牌；剩余不足 60 秒时先刷新。
func (s *Session) Access(ctx context.Context) (Credentials, error) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return Credentials{}, err
	}
	defer unlock()
	cred, found, err := s.Load()
	if err != nil {
		return cred, err
	}
	if !found {
		return cred, Failure("auth_required", "尚未登录，请运行 xpc auth login", ExitAuth)
	}
	if cred.AccessExpiresAt > s.now().Add(60*time.Second).Unix() {
		return cred, nil
	}
	return s.refreshLocked(ctx, cred)
}

// ForceRefresh 在服务端报告 token_expired 时调用。
func (s *Session) ForceRefresh(ctx context.Context, stale string) (Credentials, error) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return Credentials{}, err
	}
	defer unlock()
	cred, found, err := s.Load()
	if err != nil {
		return cred, err
	}
	if !found {
		return cred, Failure("auth_required", "尚未登录，请运行 xpc auth login", ExitAuth)
	}
	if cred.AccessToken != stale {
		return cred, nil // 另一个进程已刷新
	}
	return s.refreshLocked(ctx, cred)
}

func (s *Session) refreshLocked(ctx context.Context, cred Credentials) (Credentials, error) {
	if cred.RefreshExpiresAt <= s.now().Unix() {
		return cred, Failure("auth_required", "登录已过期，请重新运行 xpc auth login", ExitAuth)
	}
	var pair TokenPair
	err := s.Client.Do(ctx, "POST", "/auth/refresh", nil, map[string]string{"refresh_token": cred.RefreshToken}, "", &pair)
	if err != nil {
		e := AsError(err)
		if e.Code == "auth_required" {
			// 服务端已撤销：清掉本机凭据，避免反复使用失效令牌。
			_ = s.Secrets.Delete(CredentialKey(s.Client.Base))
			e.Message = "登录已失效（可能已在其他位置退出或被撤销），请重新运行 xpc auth login"
		}
		if e.Code != "auth_required" && e.Code != "cli_access_denied" {
			e.Code, e.Message = "auth_refresh_failed", "续期未完成，本次请求未发送："+e.Message
		}
		return cred, e
	}
	if pair.AccessToken == "" || pair.RefreshToken == "" || pair.DeviceID != cred.DeviceID {
		return cred, Failure("invalid_response", "续期响应不完整", ExitGeneral)
	}
	next := FromPair(s.Client.Base, pair)
	if next.Username == "" {
		next.Username = cred.Username
	}
	if err = SaveJSON(s.Secrets, CredentialKey(s.Client.Base), next); err != nil {
		return cred, err
	}
	return next, nil
}

// Call 发送需要登录的请求；遇到 token_expired 刷新一次后重试。
func (s *Session) Call(ctx context.Context, req Request) (interface{}, error) {
	cred, err := s.Access(ctx)
	if err != nil {
		return nil, err
	}
	var out interface{}
	err = s.Client.DoRequest(ctx, req, cred.AccessToken, &out)
	if err != nil && AsError(err).Code == "token_expired" {
		if cred, err = s.ForceRefresh(ctx, cred.AccessToken); err != nil {
			return nil, err
		}
		err = s.Client.DoRequest(ctx, req, cred.AccessToken, &out)
	}
	if err != nil && AsError(err).Code == "auth_required" {
		// 服务端已撤销该设备：清掉本机凭据，避免状态显示“已登录”却无法使用。
		s.forget(ctx, cred.AccessToken)
		e := AsError(err)
		e.Message = "登录已失效（可能已在其他位置退出或被撤销），请重新运行 xpc auth login"
		return nil, e
	}
	return out, err
}

// RawCall 返回原始 JSON，用于文件下载等需要读 Location 的场景。
func (s *Session) RawCall(ctx context.Context, req Request) (map[string]interface{}, error) {
	out, err := s.Call(ctx, req)
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]interface{})
	return m, nil
}

// forget 在锁内删除仍是 stale 令牌的本机凭据；另一个进程已刷新则保留。
func (s *Session) forget(ctx context.Context, stale string) {
	unlock, err := s.lock(ctx)
	if err != nil {
		return
	}
	defer unlock()
	if cred, found, _ := s.Load(); found && cred.AccessToken == stale {
		_ = s.Secrets.Delete(CredentialKey(s.Client.Base))
	}
}
