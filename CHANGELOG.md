# 更新日志

## 未发布

- 「最近发送」支持搜索最近 30 次记录，展开可查看通知内容、实例、端口、投递耗时、渠道结果及跳过原因。升级后保留原有的最后一条记录。
- 支持单独清空本机发送历史，不影响通知渠道及凭据。
- 管理页新增「本机提醒」开关和独立测试按钮。开启后，队列通知或管理页测试投递失败时，MaaNotify 会通过 macOS、Windows 或 Linux 的原生通知服务提醒你。同一次调用有多个渠道失败时合并为一条。

## v0.1.1

修复 MXU 默认端口被占用、自动切换端口后，MaaNotify 无法读取队列的问题。**升级后，原来只填 `send` 的任务无需修改。**

- `send` 自动查找本机 12701–12710。管理页「调用选项」中端口留空即可启用。填写端口后只连接该端口，包括手动指定的 12701。
- 多开时只汇报唯一匹配的活动任务。若无法核实活动实例、多个任务同时匹配或读取期间队列发生变化，MaaNotify 会停止发送并记录原因。
- 「最近发送」中的连接错误会显示端口和接口，便于区分超时、连接被拒绝和响应无效。

同时运行多个客户端时，建议用 `--port` 指定各自实际监听的端口。实例重名时，再用 `--instance` 指定唯一 ID。详见[端口和多开](https://github.com/AstraWhite42/MaaNotify/blob/v0.1.1/README.md#端口和多开)。

Windows 版本未做代码签名，macOS 版本使用临时签名且未经 Apple 公证。请参阅[安装说明](https://github.com/AstraWhite42/MaaNotify/blob/v0.1.1/README.md#安装)。

## v0.1.0

MaaNotify 为使用 MXU 的桌面项目提供队列通知。双击打开管理页，配置完成后即可关闭页面。MXU 调用时静默发送，无需常驻。

- 支持 Bark、Telegram、SMTP 邮件、钉钉、Discord 私信、Server 酱、Gotify、Qmsg 和 Webhook，可同时发送到多个账号或设备。
- 自动汇总成功、失败、取消和跳过的任务，列出失败任务名称，支持按成功或失败筛选通知。
- 管理页可测试渠道、查看最近投递结果、复制 MXU 调用参数。密钥保存在系统凭据库。
- 支持来源项目图标，内置 MaaEnd、M9A、MaaYYs、MRA 和 MaaLYSK 的图标地址，无法获取时使用黎风图标。

请按操作系统和处理器架构下载附件。Mac 用户选择 `macos-universal.zip`，常见 Windows 电脑选择 `windows-x64.zip`。应用未经 Apple 公证或 Windows 代码签名。请参阅[安装与接入说明](https://github.com/AstraWhite42/MaaNotify#安装)。
