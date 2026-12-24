package channel

type field struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Default  string `json:"default,omitempty"`
	Optional bool   `json:"optional,omitempty"`
}

type provider struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Fields []field `json:"fields"`
}

func textField(k, n string) field { return field{Key: k, Label: n, Kind: "text"} }

func secret(k, n string) field { return field{Key: k, Label: n, Kind: "password"} }

func serverField(addr string) field {
	return field{Key: "server", Label: "服务器地址", Kind: "url", Default: addr}
}

func optional(f field) field { f.Optional = true; return f }

var Providers = []provider{
	{"bark", "Bark", []field{secret("key", "Device Key"), serverField("https://api.day.app")}},
	{"telegram", "Telegram", []field{
		secret("key", "Bot Token"),
		textField("chat", "Chat ID"),
		optional(textField("topic", "话题 ID")),
	}},
	{"email", "SMTP 邮件", []field{
		textField("server", "SMTP 主机名"),
		{Key: "port", Label: "端口", Kind: "number", Default: "465"},
		{Key: "tls", Label: "连接方式", Kind: "tls", Default: "implicit"},
		textField("from", "发件人"),
		textField("to", "收件人（多个地址用逗号分隔）"),
		optional(textField("user", "用户名")),
		optional(secret("password", "密码或授权码")),
	}},
	{"dingtalk", "钉钉", []field{secret("key", "Access Token"), optional(secret("secret", "加签密钥"))}},
	{"discord", "Discord", []field{secret("key", "Bot Token"), textField("user", "接收方用户 ID")}},
	{"serverchan", "Server 酱", []field{secret("key", "SendKey（支持 Server 酱 3）")}},
	{"gotify", "Gotify", []field{serverField(""), secret("key", "应用令牌")}},
	{"qmsg", "Qmsg", []field{
		secret("key", "Key"),
		serverField("https://qmsg.zendee.cn"),
		optional(textField("user", "接收方 QQ")),
		optional(textField("bot", "机器人 QQ")),
	}},
	{"webhook", "Webhook", []field{{Key: "preset", Kind: "preset", Label: "请求模板", Default: "custom"}}},
}

var Presets = []provider{
	{"custom", "自定义 JSON", []field{
		secret("url", "Webhook URL"),
		optional(secret("headers", "请求头（每行一个）")),
		{Key: "body", Label: "JSON 请求体", Kind: "textarea", Default: `{"title":"{title}","content":"{content}","time":"{time}"}`},
	}},
	{"wecom", "企业微信", []field{secret("key", "Webhook Key")}},
	{"discord", "Discord Webhook", []field{secret("url", "Webhook URL")}},
	{"kook_channel", "KOOK 频道", []field{secret("key", "Bot Token"), textField("target", "频道 ID")}},
	{"kook_direct", "KOOK 私信", []field{secret("key", "Bot Token"), textField("target", "用户 ID")}},
	{"meow", "MeoW", []field{secret("target", "昵称")}},
	{"ntfy", "ntfy", []field{secret("target", "主题")}},
}
