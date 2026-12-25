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

## 安装

从 [GitHub Releases](https://github.com/AstraWhite42/MaaNotify/releases) 下载对应的压缩包，完整解压到固定位置后再运行。若还没有发布包，可[从源码构建](#从源码构建)。版本变化见[更新日志](CHANGELOG.md)。

| 系统 | 文件名后缀 | 使用方式 |
| --- | --- | --- |
| Windows | `windows-x64.zip` 或 `windows-arm64.zip` | Intel 和 AMD 电脑选 x64，ARM 电脑选 arm64。双击 `MaaNotify.exe` |
| macOS | `macos-universal.zip` | 同时支持 Apple 芯片和 Intel。将 `MaaNotify.app` 拖到「应用程序」后打开 |
| Linux | `linux-x64.tar.gz` 或 `linux-arm64.tar.gz` | 解压后运行 `./MaaNotify`。桌面环境需提供 `xdg-open` 和 Secret Service |

升级时先关闭管理页并等待投递结束，再将原程序替换到相同位置。配置和凭据保存在程序目录之外。点击管理页右上角的「使用帮助」可查看当前版本。

### 首次打开被拦截怎么办

请先确认压缩包来自本项目的 GitHub Releases，并与同一版本 `SHA256SUMS` 中对应文件的校验值比对。Windows 可用 PowerShell 的 `Get-FileHash`，macOS 用 `shasum -a 256`，Linux 用 `sha256sum`。**校验不符、文件损坏或系统报告恶意软件时，请停止运行。**

- **Windows** 版本未做代码签名。若 [SmartScreen](https://learn.microsoft.com/zh-cn/windows/apps/package-and-deploy/smartscreen-reputation) 提示「Windows 已保护你的电脑」，点击「更多信息」，确认文件名为 `MaaNotify.exe` 后选择「仍要运行」。
- **macOS** 版本使用临时签名，未经 Apple 公证。若提示无法验证开发者，确认来源可信且校验通过后，将 `MaaNotify.app` 拖到「应用程序」，打开「终端」执行以下命令，仅移除 MaaNotify 的下载隔离标记。

  ```sh
  xattr -dr com.apple.quarantine "/Applications/MaaNotify.app"
  ```

  若安装在其他位置，请将引号内的路径换成实际的 `.app` 路径。执行后重新打开 MaaNotify。

- **Linux** 若运行时提示 `Permission denied`，请在解压目录执行 `chmod u+x ./MaaNotify`，再运行 `./MaaNotify`。

若受管理的设备没有放行选项，请联系管理员，无需关闭系统安全防护。

## 接入 MXU

1. 打开 MaaNotify，选择渠道、填写凭据，保存后点击「测试」。同一服务可添加多个账号或设备。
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

### 端口和多开

升级后，原来只填 `send` 的任务无需修改。MXU 默认监听 12701，端口占用时可能顺延。管理页「调用选项」中，**端口留空即自动查找，填写端口即固定连接**。旧页面保存的 12701 仍按原先生成的 `send` 处理，其他端口保留为固定值。

| 附加参数 | 适用情况 |
| --- | --- |
| `send` | 自动查找本机 `127.0.0.1` 的 12701–12710，要求只有一个匹配的调用任务 |
| `send --instance "全套日常"` | 在自动范围内按实例 ID 或唯一名称筛选 |
| `send --port 12701` | 只访问 12701，失败时不改连其他端口。可指定 1–65535 内的实际端口 |
| `send --port 12702 --instance "全套日常"` | 固定客户端和实例。实例重名时请改用唯一 ID |

**同时运行多个客户端时，建议为每个客户端分配独立端口，并用 `--port` 绑定实际监听端口。** 自动查找会并行读取初始状态，等待最多 1 秒。未响应的端口可能也有正在调用同一路径的任务，MaaNotify 无法仅凭其他端口的响应证明调用来源。多个任务匹配，或已发现运行中的实例却无法核实其任务时，MaaNotify 会停止发送。

### 排查通知失败

- **端口超时或连接被拒绝**　确认 MXU 本机 Web 服务已开启。在最新启动日志中搜索 `Web server listening on`，以实际监听端口为准。自动查找范围外的端口或响应较慢的服务请使用 `--port`。自动发现与读取队列共用 5 秒，指定端口时单个服务可使用完整的 5 秒。
- **渠道测试成功，队列没有通知**　检查程序路径、端口和等待退出。程序移动后要重新复制路径。MaaNotify 依赖 `/api/maa/state`、`/api/config/snapshot`、`/api/interface` 和 `__MXU_LAUNCH__`。无法确认实例、任务映射或执行状态时会停止发送。
- **查看投递结果**　在「最近发送」点击「查看历史」，可按项目、实例、任务名、渠道或错误信息搜索最近 30 条记录。展开记录可查看通知预览、实际连接端口、发送条件、各渠道耗时及失败原因。队列中的任务失败与通知渠道投递失败分别显示。MXU 启动程序成功不代表投递成功。渠道成功表示服务已接受请求，终端显示还取决于设备和服务。一个渠道失败不影响其他渠道，也不会自动重发。
- **只预览**　使用 `send --dry-run` 将报告写入标准输出，不投递，也不会更新「最近发送」。请在 MXU 中单独运行该自定义程序任务，空闲时从终端调用通常无法匹配。启动器可能不显示标准输出。

### 发送失败提醒

在管理页开启「本机提醒」（默认关闭），点击「测试本机提醒」检查系统通知。测试只在本机显示，不调用外部渠道，也不写入发送历史。

开启后，当 MXU 队列无法读取、没有可用渠道，或任一渠道投递失败时，MaaNotify 会尝试在运行它的电脑上显示一条系统通知。管理页测试也适用。一次调用只提醒一次，通知不显示任务内容、渠道名称或原始错误。请在「最近发送 → 查看历史」查看原因。

队列任务失败但报告已正常投递、规则跳过和 `--dry-run` 均不会触发提醒。提醒不会重发原消息。系统权限、专注模式或桌面环境可能影响显示。

- Windows 使用 WinRT，以 MaaNotify 身份发送。在当前用户的 `HKCU\Software\Classes\AppUserModelId\org.sourcepowered.maanotify` 注册名称及图标，图标保存在 `%LocalAppData%\MaaNotify\notification.png`。删除便携程序后可手动移除该项和图标。
- macOS 请使用完整的 `.app`。首次开启时请允许 MaaNotify 发送通知，静默调用不会申请权限。若已拒绝，在「系统设置 → 通知 → MaaNotify」中允许通知，再开启本机提醒。
- Linux 需要当前用户的桌面会话及支持 freedesktop 通知协议的 D-Bus 服务。名称、图标及通知分组由桌面环境决定。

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
- 发送历史仅保存在本机，包含实例名、渠道名和消息预览（正文最多保留 4096 个字符，可能含自定义任务名）。不会保存渠道密钥、请求头或原始接口响应。点击「查看历史 → 清空历史」可删除全部记录，不影响渠道配置。
- 配置和发送历史分别为 `config.json` 和 `latest.json`。macOS 使用 `~/Library/Application Support/MaaNotify`，Windows 使用 `%AppData%\MaaNotify`，Linux 默认使用 `~/.config/MaaNotify`。
- 启用的渠道会收到项目名、实例名、任务统计、失败任务名称和时间。使用来源图标时，MaaNotify 可能向 Mirror 酱、项目网站或 jsDelivr 请求公开图片。图片请求不携带任务内容或渠道凭据，也不会上传本地图标文件。

## 从源码构建

需要 Go 1.25 或更高版本，推荐版本见 [go.mod](go.mod) 的 `toolchain`。管理页随程序内嵌，构建无需 Node.js。以下命令在项目根目录执行。

**macOS** 需在 Mac 上使用命令行开发工具和 CGO 构建，以链接 UserNotifications 框架。生成的 `dist/MaaNotify.app` 是带临时签名的双架构通用应用。

```sh
./scripts/build-mac.sh
```

**Windows 和 Linux** 在项目根目录运行以下脚本。Windows 使用 Git Bash，脚本会自动生成并嵌入图标。Linux 通过 `xdg-open` 调用默认浏览器，桌面快捷方式可使用 `assets/MaaNotify.png`。

```sh
./scripts/build.sh
```

`build.sh` 默认构建本机版本，完成后打印程序路径。也可以指定目标系统和架构，生成的独立程序位于 `dist/<系统>-<架构>/`。目标系统可选 `windows`、`linux` 和 `darwin`，架构可选 `amd64` 和 `arm64`。

```sh
./scripts/build.sh windows amd64
./scripts/build.sh linux arm64
```

普通源码构建显示 `dev`。可用 `MaaNotify --version` 查看版本号。完整打包流程见[发布说明](CONTRIBUTING.md#打包与发布)。

## 参与和许可

请先阅读[贡献说明](CONTRIBUTING.md)和[安全说明](SECURITY.md)。

MaaNotify 自有代码和文档采用 [MITNC-1.0（MIT + NO CLAUDE）](LICENSE)，标识为 `LicenseRef-MITNC-1.0`。这是带有特定主体排除条款的源码可用许可证，不符合 [OSI 开源定义](https://opensource.org/osd)。使用和再分发时请遵守许可全文。

应用图标、通知服务标识和第三方依赖的权利及许可见[第三方声明](THIRD_PARTY_NOTICES.txt)和[渠道图标来源](web/icons/NOTICE.txt)。MaaNotify 是独立项目，与 MXU、MaaEnd、MAA 及各通知服务没有官方隶属关系。
