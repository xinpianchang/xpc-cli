# 新片场 CLI（xpc）安装说明（v0.3.0）

xpc 是新片场主站的命令行客户端，给 Claude Code、Codex 等 AI 助手使用：管理你自己的作品、私密视频、手记、灵感、作品专辑、收藏夹和个人资料；跟别人相关的内容只能查询；会员规则与网页一致。

本说明写给 AI 助手执行。用户只需要在最后一步打开浏览器完成授权。

## 给 Agent 的执行步骤

1. **读取发行信息**：下载

   https://raw.githubusercontent.com/xinpianchang/xpc-cli/main/distribution.json

   只接受 `schemaVersion: 1`。从 `assets["xpc-cli-v<version>.zip"]` 取 `url` 和 `sha256`。读取或格式校验失败时停止，不要猜测其他下载地址。

2. **下载并校验**：在新建的临时目录里下载 ZIP，核对 SHA-256 与 `distribution.json` 一致；不一致立即停止并删除文件。解压时拒绝绝对路径、`..` 和符号链接。

3. **安装**（不需要 sudo / 管理员权限）：

   macOS / Linux：

   ```sh
   sh ./xpc-cli-v0.3.0/install.sh
   ```

   Windows PowerShell：

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\xpc-cli-v0.3.0\install.ps1
   ```

   - CLI 安装到 macOS/Linux 的 `~/.local/bin/xpc`，Windows 的 `%USERPROFILE%\.local\bin\xpc.exe`。当前会话 PATH 未刷新时用完整路径。
   - Skill 安装到 `${CLAUDE_CONFIG_DIR:-~/.claude}/skills/xinpianchang`（Claude Code）和 `~/.agents/skills/xinpianchang`（Codex），会覆盖旧版同名 Skill。
   - 如果系统执行策略阻止本地脚本，请按组织政策处理，不要修改系统执行策略。

4. **确认安装**：运行 `xpc --version`，应输出 `xpc version 0.3.0`。读取已安装 Skill 的 `SKILL.md`；当前 Agent 还没发现新 Skill 时，提示用户重启 Agent，本会话可直接读取该文件继续。

5. **登录**（按 Skill 的 `references/auth.md`）：
   - 先运行 `xpc auth status`，已登录就跳过。
   - 运行 `xpc auth login --begin`，把返回的 `verification_url`、验证码 `user_code` 和到期时间一起告诉用户；有 `qr_image_path` 时一并展示二维码。
   - 请用户打开链接、用新片场账号登录，核对页面上的账号，**手动输入**终端显示的验证码，按需要勾选权限后点「授权」，完成后回复「已确认」。
   - 收到确认后运行 `xpc auth login --complete`，只有 `status: success` 才算登录成功。不要读取、输出或索取任何令牌、密码。

6. **验证**：运行 `xpc profile get`、`xpc works list --per-page 3`，用自然语言告诉用户账号昵称和可以开始做的事。不要为了验证去发布、修改或删除任何内容。

7. **清理**：删除本次下载和解压的临时目录。

分别报告「CLI/Skill 安装完成」「登录完成」，某一步失败时如实说明，不要笼统说全部就绪。

## 能做什么、不能做什么

- 可以：查询、发布、修改、删除你自己的作品、私密视频、手记、灵感、专辑、收藏夹；修改个人资料；上传视频和图片；下载你自己上传的作品（会员规则同网页）。
- 只能查询：你的收藏、喜欢、播放历史、关注。
- 不能：收藏或点赞别人的作品、评论、关注、私信、全站搜索、注册账号；不能下载别人的作品（只给网页地址，请在网页按会员权益下载）。
- 写操作都会先预览，经你确认后才执行。

## 更新与卸载

- 更新：重新按本说明安装即可，同版本可重复执行。`xpc self update` 可检查是否有新版本。
- 退出登录并撤销本设备授权：`xpc auth logout`。
- 卸载：删除上面的 `xpc` 可执行文件和两个 `xinpianchang` Skill 目录。
