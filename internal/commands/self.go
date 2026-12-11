package commands

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/xinpianchang/xpc-cli/internal/client"
)

// UpdateView 是 self update 的输出。
type UpdateView struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version,omitempty"`
	UpdateAvailable bool   `json:"update_available"`
	InstallURL      string `json:"install_url,omitempty"`
	Message         string `json:"message,omitempty"`
}

type manifest struct {
	Version    string `json:"version"`
	InstallURL string `json:"install_url"`
}

func selfCommand(a *App) *cobra.Command {
	self := &cobra.Command{Use: "self", Short: "检查版本更新"}
	var check bool
	update := &cobra.Command{
		Use:   "update",
		Short: "检查是否有新版本；不会自动替换本机文件，升级请按 install_url 重新安装",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			view, err := checkUpdate(cmd.Context(), a.Timeout)
			if err != nil {
				return err
			}
			return a.emit(view)
		},
	}
	update.Flags().BoolVar(&check, "check", true, "只检查版本（默认）")
	self.AddCommand(update)
	return self
}

func checkUpdate(ctx context.Context, timeout time.Duration) (*UpdateView, error) {
	view := &UpdateView{CurrentVersion: Version, InstallURL: VersionInstallURL}
	if VersionManifestURL == "" {
		view.Message = "此构建未配置发行渠道，无法检查更新"
		return view, nil
	}
	if !strings.HasPrefix(VersionManifestURL, "https://") {
		return nil, client.Failure("invalid_manifest", "版本地址必须使用 HTTPS", client.ExitGeneral)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", VersionManifestURL, nil)
	if err != nil {
		return nil, client.Failure("invalid_manifest", "版本地址无效", client.ExitGeneral)
	}
	req.Header.Set("User-Agent", client.UserAgent())
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		return nil, &client.Error{Code: "network_error", Message: "无法获取版本信息", Retryable: true, Exit: client.ExitRetryable}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &client.Error{Code: "network_error", Message: "版本信息服务返回 HTTP " + strconv.Itoa(resp.StatusCode), Retryable: true, Exit: client.ExitRetryable}
	}
	var m manifest
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&m); err != nil || m.Version == "" {
		return nil, client.Failure("invalid_manifest", "版本信息格式错误", client.ExitGeneral)
	}
	view.LatestVersion = m.Version
	view.UpdateAvailable = compareVersion(m.Version, Version) > 0
	if m.InstallURL != "" && strings.HasPrefix(m.InstallURL, "https://") {
		view.InstallURL = m.InstallURL
	}
	return view, nil
}

// compareVersion 比较 x.y.z；无法解析的部分按 0 处理。
func compareVersion(a, b string) int {
	pa, pb := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < 3; i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(strings.SplitN(pa[i], "-", 2)[0])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(strings.SplitN(pb[i], "-", 2)[0])
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}
