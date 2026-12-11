# 认证与账号

## auth login

```sh
xpc auth login --begin      # Agent：发起授权，立即返回链接、验证码、二维码
xpc auth login --complete   # 用户在网页确认后检查一次
xpc auth login --force      # 忽略已有登录，重新授权（例如补勾写权限）
```

流程（与 Shotlab CLI 一致）：

1. `--begin` 返回 `status: pending` 时，在同一条消息里告诉用户：打开 `verification_url`（或扫描 `qr_image_path` 二维码），用新片场账号登录，核对页面上的账号，**手动输入**终端显示的验证码 `user_code`（为防钓鱼，链接不预填），勾选需要的权限后点「授权」，完成后回复「已确认」。
2. 授权页只有 4 个勾选项：**查看我的内容**（必选）、**发布和修改我的内容**、**删除我的内容**、**下载我自己的作品**（后 3 项默认不勾），最下面有「全选以上」。按本次任务提醒用户勾哪几项，不要默认让用户全选。
3. 用户回复后执行 `--complete`。仍是 `authorization_pending` 就再等；按 `retry_after_seconds` 串行查询，不并发轮询。`service_unavailable` 时可直接再 `--complete`，不用重新发码。
4. 只有 `status: success` 才算登录成功，说明账号昵称和实际授予的权限。

| 错误码 | 处理 |
| --- | --- |
| `access_denied` | 用户点了拒绝，不自动重试 |
| `expired_token` / `no_pending_login` | 授权已过期（约 10 分钟），重新 `--begin` |
| `cli_access_denied` | 账号暂未开通 CLI，请用户联系新片场 |
| `cli_access_suspended` | 账号因异常使用被暂停 CLI，请用户联系客服，不要重试 |
| `cli_unavailable` | 服务端未开放 CLI |

安全提示：授权页显示的账号必须是用户本人；不是本人就点拒绝。CLI 不能注册账号，未注册的用户先去网页或 App 注册。

## auth status

只读本机凭据，不联网。看 `logged_in`、`credential_status`、`granted_scopes`、`missing_scopes`。`access_expired` 时业务命令会自动续期。

## auth devices / revoke-device

```sh
xpc auth devices                          # 已授权的 CLI 设备，current=true 是本机
xpc auth revoke-device --device-id dev_x  # 撤销某台设备
```

撤销是写操作，先向用户确认。

## auth logout

撤销本设备并删除本机凭据；`--local-only` 只删本机。只在用户明确要退出时执行。

## 权限（scope）

| 组 | scope |
| --- | --- |
| 读取 | user.info、profile.read、works.read、works.text.read、notes.read、muse.read、albums.read、favorites.read、activity.read |
| 发布和修改 | profile.write、works.write、notes.write、muse.write、albums.write、favfolders.write |
| 删除 | content.delete |
| 下载 | works.download（只限本人作品） |
