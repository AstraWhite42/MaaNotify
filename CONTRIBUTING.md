# 参与 MaaNotify

提交问题时请提供操作系统和架构、MXU 及来源项目版本、复现步骤、预期和实际结果。说明问题发生在管理页测试、MXU 单独调用还是整轮队列中。涉及敏感信息时请先阅读[安全说明](SECURITY.md)。

## 代码结构

`main.go` 解析命令行参数、嵌入静态资源，并根据启动方式选择管理页或静默投递。

| 目录 | 职责 |
| --- | --- |
| `internal/mxu` | 匹配运行实例、读取队列、生成报告、查找来源项目图标 |
| `internal/notify` | 判断发送条件、选择目标、并发投递和汇总结果 |
| `internal/desktop` | 本机提醒、各平台通知权限检查与原生通知提交 |
| `internal/channel` | 渠道字段、请求格式、响应校验与 SMTP 投递 |
| `internal/config` | 用户配置、系统凭据库和发送历史 |
| `internal/server` | 本机管理服务、会话校验、浏览器启动和自动退出 |
| `web` | 管理页及渠道图标 |
| `assets` | 应用图标原图 |
| `scripts` | 桌面平台构建和 macOS 应用打包 |

## 本地检查

```sh
gofmt -l .
go mod tidy -diff
go mod verify
go vet ./...
go test ./...
node --check web/app.js
```

支持竞态检测的开发环境可运行 `go test -race ./...`。构建命令见 [README](README.md#从源码构建)。测试使用临时目录、模拟凭据库和本机服务，避免依赖个人配置或真实通知账号。

## 修改通知渠道

- 在 `internal/channel/providers.go` 定义字段和预设，在同目录的独立文件中实现发送，通过 `Config.Deliver` 接入。凭据使用专用密码字段，避免写入配置、错误信息或投递结果。
- 请求失败、服务端拒绝和成功响应都应有对应测试。请使用本地模拟服务或测试用 HTTP Transport。
- 更新管理页资源时检查 `main.go` 的嵌入清单。新增图标请注明来源和许可，更新依赖时同步第三方声明。
- 队列识别和报告内容由 `internal/mxu` 负责，新增适配请用脱敏数据覆盖多实例和前序任务状态。

提交贡献前请确认有权按[项目许可证](LICENSE)提供相关内容。

## 验证 MXU 端口与实例匹配

自动查找范围对应 [MXU 的端口回退规则](https://github.com/MistEO/MXU/blob/99714174dfc6fae4242690c1e90d78614d345dd5/src-tauri/src/web_server.rs#L388-L439)，只覆盖从默认端口开始的十个候选。自定义程序启动参数不包含自动注入的实际端口。更改范围时同时检查 CLI 帮助、管理页和 README。

用 `httptest` 动态端口测试发现逻辑，避免占用用户的 MXU 端口。初次状态请求可独立超时，活动实例的配置读取失败则必须阻止投递。项目资料与最终队列复核只能来自唯一选中的服务，探测过程不得读取渠道凭据或发送通知。修改匹配条件时请覆盖多开、队列切换以及 `--dry-run` 不写入最近结果的行为。

## 补充项目图标

在 [internal/mxu/icons.json](internal/mxu/icons.json) 中以 GitHub 仓库的 `owner/repo` 为键，按优先级填写公开 HTTPS 图片直链。匹配时忽略仓库名大小写，不依赖项目显示名。列表随程序编译，无需单独分发。

优先选用接收设备可直接访问的小尺寸 PNG 或 JPEG。地址应无需登录、无需跳转、不含临时令牌，图片不超过 2 MiB，宽高均不超过 2048 像素。请注明图片来源，确认允许外部引用。使用 `go test ./internal/mxu` 检查映射格式与回退顺序，另行验证真实图片链接。

## 打包与发布

版本标签使用 `v主版本.次版本.修订号`，预发布可追加 `-alpha.1`、`-beta.1` 或 `-rc.1` 等正整数序号。每个版本在 [CHANGELOG.md](CHANGELOG.md) 中对应一个二级标题，例如 `## v0.1.0`。标题下的正文会成为 GitHub Release 说明，链接应使用完整网址。

在安装了命令行开发工具的 macOS 上可以本地试打包。参数必须匹配更新日志中的版本，无需创建标签。

```sh
./scripts/package.sh v0.1.0
(cd dist/release/v0.1.0/assets && shasum -a 256 -c SHA256SUMS)
```

脚本将五个压缩包和校验清单写入 `dist/release/<版本>/assets/`，将发布正文写入同级的 `notes.md`。完整版本号用于管理页和 `--version`。macOS 的短版本号使用三段数字，构建号取自 GitHub Actions 运行编号，本地默认为 1。

正式发布时，先确认目标提交已推送且通过 CI，再为该提交创建带注释的版本标签并单独推送该标签。推送 `v*` 标签会触发 [Release 工作流](.github/workflows/release.yml)。三平台检查和打包均通过后，发布任务校验附件并创建 Release，再从 GitHub 下载附件核对 SHA-256。正式版设为 Latest，预发布版不替换 Latest。若下载复核失败，请先核查已发布的附件。
