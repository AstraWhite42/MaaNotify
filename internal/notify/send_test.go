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
		out, err := SendTest(s, cfg, tc.id, nil)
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

func TestFailedTestAlert(t *testing.T) {
	s := config.New(t.TempDir())
	cfg := config.Config{Channels: []channel.Config{
		{Name: "private", Type: "bark", Enabled: true},
		{Name: "private", Type: "telegram", Enabled: true},
	}}
	var alerts []string
	out, err := SendTest(s, cfg, "", func(title, body string) {
		if s.Latest() == nil {
			t.Fatal("alert before history")
		}
		alerts = append(alerts, title+body)
	})
	if err != nil || len(out.Items) != 2 || len(alerts) != 1 || !strings.Contains(alerts[0], "测试通知失败") || !strings.Contains(alerts[0], "2 个渠道中有 2 个") || strings.Contains(alerts[0], "private") {
		t.Fatal(out, err, alerts)
	}
	rows, err := s.History()
	if err != nil || len(rows) != 1 {
		t.Fatal("alert changed history")
	}
}

func TestNoAlertOnDeliveredFailureReport(t *testing.T) {
	r := config.Result{Kind: "mxu", Title: "前序任务中有 1 项失败", Items: []config.Delivery{{Provider: "bark"}}}
	alertFailure(r, false, func(string, string) { t.Fatal("successful delivery caused alert") })
}
