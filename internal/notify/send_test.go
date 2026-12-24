package notify

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"MaaNotify/internal/channel"
	"MaaNotify/internal/config"
)

func TestManualTargets(t *testing.T) {
	var calls atomic.Int32
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["title"] != "[MaaNotify] 通知测试" || !strings.HasSuffix(body["icon"], "/web/mark.png") {
			t.Error("bad test notification", err)
		}
		calls.Add(1)
		fmt.Fprint(w, `{"code":200}`)
	}))
	defer endpoint.Close()
	s := config.New(t.TempDir())
	cfg := config.Config{Rule: "failure"}
	for _, id := range []string{"a", "b", "c"} {
		cfg.Channels = append(cfg.Channels, channel.Config{ID: id, Type: "bark", Name: id, Enabled: id != "c", Values: map[string]string{"server": endpoint.URL, "key": id}})
	}
	for _, tc := range []struct{ id, want string }{{"", "ab"}, {"b", "b"}, {"c", "c"}} {
		calls.Store(0)
		out, err := SendTest(s, cfg, tc.id)
		if err != nil {
			t.Fatal(err)
		}
		var got string
		for _, item := range out.Items {
			if item.Error != "" || !item.IconIncluded {
				t.Error("expected test notification with icon", item)
			}
			got += item.Name
		}
		if got != tc.want || int(calls.Load()) != len(tc.want) || out.Label != "测试通知" {
			t.Errorf("id %q: got %q, want %q", tc.id, got, tc.want)
		}
	}
}
