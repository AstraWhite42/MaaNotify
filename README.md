<p align="center">
  <img src="assets/MaaNotify.png" width="132" alt="MaaNotify">
</p>

# MaaNotify

给使用 MXU 的桌面项目加上队列通知。双击打开本机管理页，配好渠道后就可以关掉页面。MXU 执行到「自定义程序」时，MaaNotify 会汇总前序任务、发送通知并退出。

> **[MaaEnd] 前序任务中有 1 项失败**<br>
> 本轮已成功 3 项，失败 1 项。<br>
> 失败任务：信用商店<br>
> 2026-12-24 20:30:00 · 日常

支持 macOS、Windows 和 Linux 桌面。无需修改项目源码或安装常驻服务。已在 MaaEnd 上验证 MXU 调用和 Bark 推送。其他项目的兼容性取决于 MXU 提供的本机接口与任务格式。

## 接入 MXU

1. [从源码构建](#从源码构建)，把 MaaNotify 放在固定位置后打开。选择渠道、填写凭据，保存后点击「测试」。同一服务可添加多个账号或设备。
2. 在 MXU 开启本机 Web 服务，保持局域网访问关闭。在「特殊任务」中添加「自定义程序」。
3. 从 MaaNotify 管理页的「接入 MXU」复制路径和参数，按下表填写。将通知任务移到需要汇报的位置，保存 MXU 配置。
4. 单独运行该通知任务。收到「外部通知测试」后，将它放到队尾即可汇报整轮结果。

| MXU 设置 | 填写内容 |
| --- | --- |
| 程序路径 | 管理页复制的完整路径。macOS 要指向 `.app/Contents/MacOS/MaaNotify` |
| 附加参数 | `send`，多开时使用「调用选项」生成的参数 |
| 等待退出 | 开启 |
| 已运行时跳过、通过 cmd 启动 | 关闭 |

### 什么情况下会发送

默认「始终发送」。选「仅失败时」会在至少一项失败时发送，选「仅成功时」要求前序任务全部成功。取消和跳过单独计数。手动测试和单独运行通知任务都会忽略发送条件。

只统计当前队列中位于通知任务之前、已结束的任务，自动排除指向同一可执行文件的通知任务。失败任务优先显示自定义名称。**如果队列提前停止，没有执行到通知任务，就不会发送。**

### 多开与排查

- **多开**　默认连接 `127.0.0.1:12701`，按执行路径匹配当前实例。不同客户端可指定不同端口，实例重名时请指定 ID。例如 `send --port 12702 --instance "全套日常"`。
- **渠道测试成功，队列没有通知**　检查程序路径、端口和等待退出。程序移动后要重新复制路径。MaaNotify 依赖 `/api/maa/state`、`/api/config/snapshot`、`/api/interface` 和 `__MXU_LAUNCH__`。无法确认实例、任务映射或执行状态时会停止发送。
- **查看投递结果**　打开「最近发送」查看每个渠道的结果。MXU 启动程序成功不代表投递成功。渠道成功表示服务已接受请求，终端显示还取决于设备和服务。一个渠道失败不影响其他渠道，也不会自动重发。
- **只预览**　使用 `send --dry-run` 将报告写入标准输出，跳过投递。此时 MXU 仍须正在执行匹配的通知任务，启动器可能不显示标准输出。

## 通知渠道

支持 Bark、Telegram、SMTP 邮件、钉钉、Discord 私信、Server 酱、Gotify、Qmsg 和 Webhook。SMTP 支持直接 TLS 和 STARTTLS，服务器不能建立加密连接时会停止投递。

Webhook 提供企业微信、Discord、KOOK 频道、KOOK 私信、MeoW 和 ntfy 六个预设。选择自定义 JSON 时，请求头每行填写一组，将变量放在 JSON 字符串内。

```json
{
  "title": "{title}",
  "content": "{content}",
  "time": "{time}",
  "icon": "{icon}"
}
```

### 通知图标

Bark、ntfy 和 Discord Webhook 自动附带图标链接。自定义 Webhook 可在模板里使用 `{icon}`。MaaNotify 会依次检查以下来源，找到可用图片后即停止查找。

1. 根据 MXU 提供的 GitHub 仓库地址匹配[内置图标列表](internal/mxu/icons.json)，依次检查列表中的地址。已收录 MaaEnd、M9A、MaaYYs、MRA 和 MaaLYSK。
2. 检查项目声明的 HTTPS 图片，或根据仓库和图标相对路径通过 jsDelivr 查找图片。
3. 找不到可用图片时使用由 jsDelivr 提供的 [MaaNotify 黎风图标](web/mark.png)。管理页的测试通知也使用这张图标。

每次通知最多用 4 秒查找来源图标。接收端只会收到一个图标地址，如果它无法访问该地址，通知可能只显示文字。

## 数据和隐私

- 管理页只监听本机随机端口。关页后服务自动退出，意外断开时约三分钟后退出。再次管理请重新打开应用。
- 设备密钥、密码、Webhook URL 和自定义请求头存入系统凭据库。Linux 桌面需要可用的 Secret Service。渠道名称、收件人、服务器地址和消息模板等普通字段保存在本机，请勿在这些字段填写密钥。
- 配置和最近一次结果分别为 `config.json` 和 `latest.json`。macOS 使用 `~/Library/Application Support/MaaNotify`，Windows 使用 `%AppData%\MaaNotify`，Linux 默认使用 `~/.config/MaaNotify`。
- 启用的渠道会收到项目名、实例名、任务统计、失败任务名称和时间。使用来源图标时，MaaNotify 可能向 Mirror 酱、项目网站或 jsDelivr 请求公开图片。图片请求不携带任务内容或渠道凭据，也不会上传本地图标文件。

## 从源码构建

需要 Go 1.25 或更高版本，推荐版本见 [go.mod](go.mod) 的 `toolchain`。管理页随程序内嵌，构建无需 Node.js。以下命令在项目根目录执行。

**macOS** 需要命令行开发工具。生成的 `dist/MaaNotify.app` 使用本机临时签名，未经过 Apple 公证。

```sh
./scripts/build-mac.sh
```

**Windows 和 Linux** 在项目根目录运行以下脚本。Windows 使用 Git Bash，脚本会自动生成并嵌入图标。Linux 通过 `xdg-open` 调用默认浏览器，桌面快捷方式可使用 `assets/MaaNotify.png`。

```sh
./scripts/build.sh
```

脚本默认构建本机版本，完成后打印程序路径。也可以指定目标系统和架构，生成的独立程序位于 `dist/<系统>-<架构>/`。目标系统可选 `windows`、`linux` 和 `darwin`，架构可选 `amd64` 和 `arm64`。

```sh
./scripts/build.sh windows amd64
./scripts/build.sh linux arm64
```

## 参与和许可

请先阅读[贡献说明](CONTRIBUTING.md)和[安全说明](SECURITY.md)。

MaaNotify 自有代码和文档采用 [MITNC-1.0（MIT + NO CLAUDE）](LICENSE)，标识为 `LicenseRef-MITNC-1.0`。这是带有特定主体排除条款的源码可用许可证，不符合 [OSI 开源定义](https://opensource.org/osd)。使用和再分发时请遵守许可全文。

应用图标、通知服务标识和第三方依赖的权利及许可见[第三方声明](THIRD_PARTY_NOTICES.txt)和[渠道图标来源](web/icons/NOTICE.txt)。MaaNotify 是独立项目，与 MXU、MaaEnd、MAA 及各通知服务没有官方隶属关系。
