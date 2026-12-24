package channel

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestIconDelivery(t *testing.T) {
	const source = "https://img.example.org/a.png?v=1&n=2"
	for _, tc := range []struct{ source, want string }{{"", defaultIconURL}, {source, source}} {
		for _, kind := range []string{"bark", "ntfy", "discord", "custom"} {
			c := Config{Type: "webhook", Values: map[string]string{"preset": kind, "target": "test", "url": "https://test.example/hook", "body": `{"title":"{title}","source":"{icon}","text":"URL {icon}"}`}}
			if kind == "bark" {
				c = Config{Type: "bark", Values: map[string]string{"server": "https://test.example", "key": "test"}}
			}
			if !c.UsesIcon() {
				t.Fatal(kind)
			}
			var got map[string]string
			cl := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Error(err)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":200}`))}, nil
			})}
			if err := c.Deliver(Message{Project: "MXU", Title: "{icon}", Content: "text", client: cl, Icon: tc.source}); err != nil {
				t.Fatal(err)
			}
			key := map[string]string{"bark": "icon", "ntfy": "icon", "discord": "avatar_url", "custom": "source"}[kind]
			if got[key] != tc.want || tc.want == "" {
				t.Errorf("%s: %v", kind, got)
			}
			if kind == "custom" && (got["title"] != "{icon}" || got["text"] != "URL "+tc.want) {
				t.Error("unexpected template expansion", got)
			}
		}
	}
	for _, c := range []Config{{Type: "discord"}, {Type: "email"}, {Type: "webhook", Values: map[string]string{"preset": "custom", "body": `{"text":"{title}"}`}}} {
		if c.UsesIcon() {
			t.Error("unnecessary lookup")
		}
	}
}
