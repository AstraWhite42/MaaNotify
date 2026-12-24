package channel

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type webhook struct {
	Preset  string `json:"preset"`
	URL     string `json:"url"`
	Headers string `json:"headers"`
	Body    string `json:"body"`
	Token   string `json:"token"`
	Target  string `json:"target"`
}

func (c *webhook) send(m Message) error {
	now := time.Now().Format("2006-01-02 15:04:05")
	switch c.Preset {
	case "custom":
		if missing(c.URL, c.Body) {
			return ErrConfig
		}
		h := make(http.Header)
		// Accept both real newlines and literal \n.
		for _, line := range strings.Split(strings.ReplaceAll(c.Headers, `\n`, "\n"), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			key, value, ok := strings.Cut(line, ":")
			if !ok || missing(key) {
				return ErrConfig
			}
			h.Add(strings.TrimSpace(key), strings.TrimSpace(value))
		}
		// Replace once so tokens in task names remain literal.
		escape := func(s string) string {
			b, _ := json.Marshal(s)
			return string(b[1 : len(b)-1])
		}
		body := strings.NewReplacer("{title}", escape(m.Title), "{content}", escape(m.Content), "{time}", now, "{icon}", escape(m.iconURL())).Replace(c.Body)
		if !json.Valid([]byte(body)) {
			return ErrConfig
		}
		return m.post(c.URL, json.RawMessage(body), h, nil)
	case "discord":
		body := map[string]string{"content": m.Content, "avatar_url": m.iconURL()}
		return m.post(c.URL, body, nil, nil)
	case "kook_channel", "kook_direct":
		if missing(c.Token, c.Target) {
			return ErrConfig
		}
		api := "https://www.kookapp.cn/api/v3/message/create"
		if c.Preset == "kook_direct" {
			api = "https://www.kookapp.cn/api/v3/direct-message/create"
		}
		h := http.Header{"Authorization": {"Bot " + c.Token}}
		body := map[string]any{"type": 9, "target_id": c.Target, "content": "**" + m.Title + "**\n" + m.Content}
		var r struct{ Code *int }
		if err := m.post(api, body, h, &r); err != nil {
			return err
		}
		if r.Code == nil || *r.Code != 0 {
			return errRejected
		}
		return nil
	case "meow":
		if missing(c.Target) {
			return ErrConfig
		}
		return m.post("https://api.chuckfang.com/"+url.PathEscape(c.Target), map[string]string{"title": m.Title, "msg": m.Content + "\n" + now}, nil, nil)
	case "ntfy":
		if missing(c.Target) {
			return ErrConfig
		}
		body := map[string]string{"topic": c.Target, "title": m.Title, "message": m.Content, "icon": m.iconURL()}
		return m.post("https://ntfy.sh/", body, nil, nil)
	case "wecom":
		if missing(c.Token) {
			return ErrConfig
		}
		api := "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=" + url.QueryEscape(c.Token)
		body := map[string]any{"msgtype": "text", "text": map[string]string{"content": m.Content}}
		var r struct{ ErrCode *int }
		if err := m.post(api, body, nil, &r); err != nil {
			return err
		}
		if r.ErrCode == nil || *r.ErrCode != 0 {
			return errRejected
		}
		return nil
	default:
		return ErrConfig
	}
}
