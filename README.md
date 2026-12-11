# 新片场 CLI（`xpc`）

[新片场](https://www.xinpianchang.com) 官方命令行客户端，面向终端用户与 AI 助手（Claude Code、Codex 等）设计，内置配套 Agent Skill（`skills/xinpianchang`）。

## 能力与权限边界

1. **本人资产可增删改**：作品、私密视频、手记、灵感、作品专辑、收藏夹、个人资料、隐私设置、获奖与合作品牌。
2. **他人相关内容严格只读**：可查询我的收藏、喜欢、播放历史与关注列表；不支持点赞、收藏、评论、关注、私信、全站搜索或注册账号。
3. **会员规则与网页一致**：会员/SVIP 权益、空间配额与审核规则由服务端统一校验，不会被 CLI 绕过。
4. **下载仅限本人上传作品**：支持下载本人上传的作品原片或转码版本；他人作品仅返回网页地址（`xpc download web-url <ID>`）。
5. **安全护栏**：采用网页设备授权码登录与细粒度 Scope 授权；凭据默认存放在系统凭据库（macOS Keychain / Windows 凭据管理器 / Linux Secret Service）；所有写操作支持 `--dry-run` 预览，并需显式确认（`--yes`）与幂等保护。

## 安装

### 方式一：下载预编译发布包（推荐）

从 [GitHub Releases](https://github.com/xinpianchang/xpc-cli/releases) 下载对应版本的 `xpc-cli-v<版本>.zip`，解压后运行安装脚本（无需 sudo，会同时安装 `xpc` 与 Claude Code / Codex Skill）：

- **macOS / Linux**：
  ```sh
  sh ./xpc-cli-v<版本>/install.sh
  ```
- **Windows (PowerShell)**：
  ```powershell
  powershell -ExecutionPolicy Bypass -File .\xpc-cli-v<版本>\install.ps1
  ```

如果使用 AI 助手安装，可直接让 Agent 阅读仓库中的 `INSTALL.md` 按步骤执行。

### 方式二：通过 `go install` 安装

需要 Go 1.25+：

```sh
go install github.com/xinpianchang/xpc-cli/cmd/xpc@latest
```

## 快速开始

### 1. 登录授权

```sh
# 终端交互式登录（会展示链接、验证码与二维码，等待浏览器确认）
xpc auth login

# 非阻塞两段式登录（适用于 AI Agent）
xpc auth login --begin
# 在浏览器中打开返回的链接并输入验证码确认后：
xpc auth login --complete
```

授权页默认仅勾选只读权限；如需发布、修改、删除或下载，可在授权页按需勾选对应权限组。

### 2. 常用命令

所有命令的 stdout 均为统一 JSON 结构 `{ "ok": true/false, "data": ..., "error": ..., "meta": ... }`：

```sh
xpc auth status                           # 查看本机登录态与已授权限
xpc profile get                           # 查看个人资料
xpc works list --per-page 10              # 查看我的作品列表
xpc works get <作品ID>                    # 查看作品编辑态详情
xpc notes list                            # 查看我的手记
xpc favorites list                        # 查看我收藏的作品（只读）
xpc download work <作品ID> -o ./out.mp4   # 下载本人上传的作品
xpc self update                           # 检查是否有新版本
xpc auth logout                           # 退出登录并撤销本设备授权
```

写操作默认需要先预览再加 `--yes` 执行：

```sh
xpc profile update --profile "导演/剪辑" --dry-run
xpc profile update --profile "导演/剪辑" --yes
```

查看完整命令列表与参数说明：

```sh
xpc --help
xpc <命令组> --help
```

## 目录结构

- `cmd/xpc`：CLI 入口
- `internal/client`：HTTP 协议封装、系统凭据库、并发续期锁
- `internal/commands`：命令定义、参数校验、上传/下载与版本检查
- `skills/xinpianchang`：配套 AI Agent Skill
- `scripts/release`：多平台发布构建脚本、安装脚本与 `INSTALL.md` 模板

## 本地开发与构建

需要 Go 1.25+：

```sh
go vet ./...
go test -race ./...
go build -trimpath -o bin/xpc ./cmd/xpc
```

构建全平台发布包（macOS / Linux / Windows）：

```sh
sh scripts/release/build.sh 0.3.0 xinpianchang/xpc-cli
```

产物位于 `dist/release-v<版本>/`，包含多平台压缩包 `xpc-cli-v<版本>.zip`、`checksums.txt`、`distribution.json` 与 `INSTALL.md`。

## License

本项目采用 [MIT License](LICENSE) 开源。
