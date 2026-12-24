package channel

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHTTPDelivery(t *testing.T) {
	for _, tc := range []struct {
		kind, preset string
		endpoints    []string
		reply        string
	}{
		{"bark", "", []string{"service.example/push"}, `{"code":200}`},
		{"telegram", "", []string{"api.telegram.org/botdemo/sendMessage"}, `{"ok":true}`},
		{"dingtalk", "", []string{"oapi.dingtalk.com/robot/send"}, `{"errcode":0}`},
		{"discord", "", []string{"discord.com/api/v9/users/@me/channels", "discord.com/api/v9/channels/42/messages"}, `{"id":"42"}`},
		{"serverchan", "", []string{"sctapi.ftqq.com/demo.send"}, `{"code":0}`},
		{"gotify", "", []string{"service.example/message"}, `{"id":1}`},
		{"qmsg", "", []string{"service.example/jsend/demo"}, `{"success":true}`},
		{"webhook", "wecom", []string{"qyapi.weixin.qq.com/cgi-bin/webhook/send"}, `{"errcode":0}`},
		{"webhook", "discord", []string{"service.example/hook"}, ""},
		{"webhook", "kook_channel", []string{"www.kookapp.cn/api/v3/message/create"}, `{"code":0}`},
		{"webhook", "kook_direct", []string{"www.kookapp.cn/api/v3/direct-message/create"}, `{"code":0}`},
		{"webhook", "meow", []string{"api.chuckfang.com/receiver"}, ""},
		{"webhook", "ntfy", []string{"ntfy.sh/"}, ""},
		{"webhook", "custom", []string{"service.example/hook"}, ""},
	} {
		t.Run(strings.TrimSuffix(tc.kind+"/"+tc.preset, "/"), func(t *testing.T) {
			c := Config{Type: tc.kind, Name: "test", Values: map[string]string{
				"preset": tc.preset, "server": "https://service.example", "key": "demo", "chat": "123", "user": "123",
				"url": "https://service.example/hook", "target": "receiver", "body": `{"text":"{content}"}`,
			}}
			if _, _, err := c.Split(); err != nil {
				t.Fatal(err)
			}
			for _, status := range []int{200, 403} {
				count := 0
				client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
					if count >= len(tc.endpoints) || r.Method != "POST" || r.URL.Host+r.URL.Path != tc.endpoints[count] {
						t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
					}
					count++
					return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(tc.reply))}, nil
				})}
				err := c.Deliver(Message{Title: "test", Content: "report", Project: "demo", client: client})
				if status == 200 && (err != nil || count != len(tc.endpoints)) || status == 403 && (err == nil || count != 1) {
					t.Fatalf("HTTP %d: %d requests, err %v", status, count, err)
				}
			}
		})
	}
}
