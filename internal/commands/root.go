// Package commands 组合新片场 CLI 的命令。
package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/xinpianchang/xpc-cli/internal/client"
)

// 构建时通过 -ldflags 注入；默认指向官方公开仓库，使 go install 构建也可检查更新。
var (
	Version            = "0.3.0"
	DefaultServer      = "https://app.xinpianchang.com"
	VersionManifestURL = "https://raw.githubusercontent.com/xinpianchang/xpc-cli/main/distribution.json"
	VersionInstallURL  = "https://github.com/xinpianchang/xpc-cli/blob/main/INSTALL.md"
)

// App 保存一次命令执行的依赖。
type App struct {
	Server   string
	Timeout  time.Duration
	Output   string
	StateDir string
	Secrets  client.Secrets
	Out      io.Writer
	Err      io.Writer
	Now      func() time.Time
	// OpenURL 可在测试中替换；默认不自动打开浏览器。
	OpenURL func(string) error
}

// Envelope 是所有命令的 stdout 结构：{ok,data,error,meta}。
type Envelope struct {
	OK    bool          `json:"ok"`
	Data  interface{}   `json:"data,omitempty"`
	Error *client.Error `json:"error,omitempty"`
	Meta  Meta          `json:"meta"`
}

// Meta 描述输出协议版本。
type Meta struct {
	SchemaVersion string `json:"schema_version"`
	CLIVersion    string `json:"cli_version"`
}

func (a *App) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *App) emit(v interface{}) error {
	enc := json.NewEncoder(a.Out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(Envelope{OK: true, Data: v, Meta: Meta{SchemaVersion: "1", CLIVersion: Version}})
}

func (a *App) emitError(err error) int {
	e := client.AsError(err)
	if e.Exit == 0 {
		e.Exit = client.ExitGeneral
	}
	enc := json.NewEncoder(a.Out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(Envelope{OK: false, Error: e, Meta: Meta{SchemaVersion: "1", CLIVersion: Version}})
	return e.Exit
}

func (a *App) server() (string, error) {
	raw := a.Server
	if raw == "" {
		raw = os.Getenv("XPC_CLI_SERVER")
	}
	if raw == "" {
		raw = DefaultServer
	}
	return client.NormalizeServer(raw)
}

func (a *App) stateDir() (string, error) {
	if a.StateDir != "" {
		return filepath.Abs(a.StateDir)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "xpc-cli"), nil
}

func (a *App) secrets() (client.Secrets, error) {
	if a.Secrets != nil {
		return a.Secrets, nil
	}
	if dir := os.Getenv("XPC_CLI_AUTH_DIR"); dir != "" {
		if !filepath.IsAbs(dir) {
			return nil, client.Failure("invalid_auth_dir", "XPC_CLI_AUTH_DIR 必须是绝对路径", client.ExitUsage)
		}
		return client.FileSecrets{Dir: dir}, nil
	}
	return client.Keyring{}, nil
}

func (a *App) session() (*client.Session, error) {
	server, err := a.server()
	if err != nil {
		return nil, err
	}
	c, err := client.New(server, a.Timeout)
	if err != nil {
		return nil, err
	}
	secrets, err := a.secrets()
	if err != nil {
		return nil, err
	}
	dir, err := a.stateDir()
	if err != nil {
		return nil, err
	}
	return &client.Session{Client: c, Secrets: secrets, LockDir: dir, Now: a.Now}, nil
}

// New 构建全部命令。
func New(a *App) *cobra.Command {
	if a.Out == nil {
		a.Out = os.Stdout
	}
	if a.Err == nil {
		a.Err = os.Stderr
	}
	client.Version = Version
	root := &cobra.Command{
		Use:           "xpc",
		Short:         "新片场命令行客户端：管理我自己的作品、手记、专辑、收藏夹和资料；跟别人相关的只能查询",
		Version:       Version,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetOut(a.Out)
	root.SetErr(a.Err)
	root.CompletionOptions.DisableDefaultCmd = true
	// 以 App 中已有的值作为默认值（测试可直接注入），否则 cobra 会把字段重置为空。
	timeout := a.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	root.PersistentFlags().StringVar(&a.Server, "server", a.Server, "服务根地址（默认生产环境；也可用 XPC_CLI_SERVER）")
	root.PersistentFlags().Lookup("server").DefValue = ""
	root.PersistentFlags().DurationVar(&a.Timeout, "timeout", timeout, "单次请求超时")
	root.PersistentFlags().StringVar(&a.Output, "output", "json", "输出格式，只支持 json")
	root.PersistentFlags().StringVar(&a.StateDir, "state-dir", a.StateDir, "本机状态目录（锁文件、二维码）")
	root.PersistentFlags().Lookup("state-dir").DefValue = ""
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if a.Output != "json" {
			return client.Failure("invalid_flags", "--output 只支持 json", client.ExitUsage)
		}
		if a.Timeout <= 0 || a.Timeout > 5*time.Minute {
			return client.Failure("invalid_flags", "--timeout 必须在 0–5 分钟之间", client.ExitUsage)
		}
		return nil
	}
	root.AddCommand(append([]*cobra.Command{authCommand(a)}, append(a.groupCommands(), selfCommand(a))...)...)
	// 分组命令本身不执行业务；未知子命令返回参数错误，而不是打印帮助后以 0 退出。
	for _, group := range root.Commands() {
		if group.HasSubCommands() && group.RunE == nil {
			group.Args = func(cmd *cobra.Command, args []string) error {
				if len(args) > 0 {
					return client.Failure("invalid_argument", fmt.Sprintf("unknown command %q for %q", args[0], cmd.CommandPath()), client.ExitUsage)
				}
				return nil
			}
			group.RunE = func(cmd *cobra.Command, args []string) error { return cmd.Help() }
		}
	}
	return root
}

// Run 执行命令并返回进程退出码。参数错误同样以 JSON 输出。
func Run(ctx context.Context, args []string, a *App) int {
	root := New(a)
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		var ce *client.Error
		if !errors.As(err, &ce) {
			msg := err.Error()
			if strings.Contains(msg, "unknown command") || strings.Contains(msg, "unknown flag") || strings.Contains(msg, "flag") || strings.Contains(msg, "argument") {
				err = client.Failure("invalid_argument", msg, client.ExitUsage)
			}
		}
		return a.emitError(err)
	}
	return 0
}

func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return client.Failure("invalid_argument", fmt.Sprintf("%s 不接受位置参数：%s", cmd.CommandPath(), strings.Join(args, " ")), client.ExitUsage)
	}
	return nil
}
