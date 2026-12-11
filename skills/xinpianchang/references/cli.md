# 帮助与版本

```sh
xpc --help
xpc works --help
xpc works publish --help
xpc --version
xpc self update      # 只检查版本
```

帮助以本次安装的实际输出为准；Skill 与 help 不一致时按 help 执行。

## 服务地址

- 默认连新片场正式环境 `https://app.xinpianchang.com`，不需要设置任何环境变量。
- 不要自行设置 `XPC_CLI_SERVER` 指向其他地址；服务地址必须是 HTTPS。

## 凭据

macOS 存钥匙串，Windows 存凭据管理器，Linux 用 Secret Service；沙箱里可设 `XPC_CLI_AUTH_DIR`（绝对路径，明文 0600，登录和后续命令必须同一个值）。不要打印、转发凭据文件。
