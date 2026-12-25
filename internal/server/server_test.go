package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zalando/go-keyring"

	"MaaNotify/internal/channel"
	"MaaNotify/internal/config"
	"MaaNotify/internal/notify"
)

func TestManagerAndSend(t *testing.T) {
	keyring.MockInit()
	const credential = "fake-device-local-test"
	var barkCalls, hookCalls atomic.Int32
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v map[string]string
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
			t.Error(err)
		}
		switch r.URL.Path {
		case "/push":
			barkCalls.Add(1)
			if v["device_key"] != credential || v["group"] != "ExampleProject" || !strings.Contains(v["body"], "日常") {
				t.Error("invalid Bark report")
			}
			if !strings.HasSuffix(v["icon"], "/web/mark.png") {
				t.Error("missing default icon for project without an icon")
			}
			fmt.Fprint(w, `{"code":200}`)
		case "/custom":
			hookCalls.Add(1)
			if _, ok := v["icon"]; ok {
				t.Error("unexpected icon in custom template without an icon field")
			}
			if v["t"] != "[ExampleProject] 前序任务中有 1 项失败" || r.Header.Get("Authorization") != credential {
				t.Error("invalid Webhook report")
			}
			http.Error(w, credential, 400)
		default:
			t.Error("unexpected request")
		}
	}))
	defer endpoint.Close()

	exe := "/tmp/MaaNotify"
	dir := t.TempDir()
	st := config.New(dir)
	ui := &manager{store: st, host: "127.0.0.1:9876", token: "test-session", exe: exe, version: "v1.2.3-beta.1"}
	handler := ui.handler(os.DirFS("../.."))
	call := func(x config.Change, token string, code int) {
		t.Helper()
		b, _ := json.Marshal(x)
		req := httptest.NewRequest("POST", "http://"+ui.host+"/api", bytes.NewReader(b))
		req.Header.Set("Origin", "http://"+ui.host)
		req.Header.Set("X-Session", token)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if x.Action == "state" && code == http.StatusOK {
			var state struct{ Version string }
			if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil || state.Version != ui.version {
				t.Fatal("missing or incorrect application version")
			}
		}
		if w.Code != code || strings.Contains(w.Body.String(), credential) {
			t.Fatalf("unexpected response to %s (%d)", x.Action, w.Code)
		}
	}
	call(config.Change{Action: "state"}, "", 403)
	call(config.Change{Action: "state"}, ui.token, 200)
	cfg := func() config.Config {
		c, err := st.Load()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	save := func(c channel.Config) {
		call(config.Change{Action: "save", Channel: c, Revision: cfg().Revision}, ui.token, 200)
	}
	save(channel.Config{Name: "模拟 Bark", Type: "bark", Enabled: true, Values: map[string]string{"server": endpoint.URL, "key": credential}})
	c := cfg().Channels[0]
	c.Name = "改名"
	save(c)
	save(channel.Config{Name: "本地 Webhook", Type: "webhook", Enabled: true, Values: map[string]string{"preset": "custom", "url": endpoint.URL + "/custom", "headers": "Authorization: " + credential, "body": `{"t":"{title}"}`}})
	call(config.Change{Action: "state"}, ui.token, 200)
	call(config.Change{Action: "rule", Rule: "failure"}, ui.token, 400)

	mxu := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/maa/state":
			io.WriteString(w, `{"instances":{"one":{"is_running":true,"task_run_state":{"overall_status":"Running","current_task_index":1,"pending_task_ids":[7,8,9],"mappings":{"7":"a","8":"b","9":"c"},"statuses":{"a":"failed","b":"running","c":"pending"}}}}}`)
		case "/api/config/snapshot":
			io.WriteString(w, `{"config":{"instances":[{"id":"one","name":"日常","tasks":[{"id":"a","taskName":"First"},{"id":"b","taskName":"__MXU_LAUNCH__","optionValues":{"__MXU_LAUNCH_OPTION__":{"values":{"program":"/tmp/MaaNotify"}}}}]}]}}`)
		case "/api/interface":
			io.WriteString(w, `{"interface":{"name":"ExampleProject","task":[{"name":"First","label":"测试"}]}}`)
		default:
			t.Error("unexpected request")
		}
	}))
	defer mxu.Close()
	port, err := strconv.Atoi(strings.Split(mxu.URL, ":")[2])
	if err != nil {
		t.Fatal(err)
	}
	var alerts []string
	opts := notify.Options{Alert: func(title, body string) { alerts = append(alerts, title+body) }, Port: port, Executable: exe}
	if err := notify.Dispatch(st, opts); err == nil || !strings.Contains(err.Error(), "本地 Webhook") {
		t.Fatal(err)
	}
	if len(st.Latest().Items) != 2 || barkCalls.Load() != 1 || hookCalls.Load() != 1 {
		t.Fatal("fan out failed")
	}
	call(config.Change{Action: "rule", Rule: "success", Revision: cfg().Revision}, ui.token, 200)
	if err := notify.Dispatch(st, opts); err != nil || barkCalls.Load() != 1 || hookCalls.Load() != 1 {
		t.Fatal("rule failed")
	}
	if len(alerts) != 1 || !strings.Contains(alerts[0], "2 个渠道中有 1 个") || strings.Contains(alerts[0], "Webhook") {
		t.Fatal(alerts)
	}
	call(config.Change{Action: "history"}, "", 403)
	call(config.Change{Action: "clearHistory"}, "", 403)
	call(config.Change{Action: "history"}, ui.token, 200)
	rows, err := st.History()
	if err != nil || len(rows) != 2 || !rows[0].Skipped || rows[0].Rule != "success" || rows[1].Instance != "日常" || rows[1].Port != port || !strings.Contains(rows[1].Body, "失败任务：测试") || rows[1].Items[0].Provider != "bark" || rows[1].Items[1].Error == "" {
		t.Fatalf("unexpected history: %+v %v", rows, err)
	}
	for _, f := range []string{"config.json", "latest.json"} {
		data, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil || bytes.Contains(data, []byte(credential)) || bytes.Contains(data, []byte("/custom")) {
			t.Fatal("missing or unredacted", f)
		}
	}
	call(config.Change{Action: "clearHistory"}, ui.token, 200)
	if st.Latest() != nil || len(cfg().Channels) != 2 {
		t.Fatal("clearing history affected config or left records")
	}
	call(config.Change{Action: "toggle", Revision: cfg().Revision, Channel: channel.Config{ID: c.ID, Enabled: false}}, ui.token, 200)
	if cfg().Channels[0].Enabled {
		t.Fatal("toggle")
	}
	for _, ch := range cfg().Channels {
		call(config.Change{Action: "delete", Revision: cfg().Revision, Channel: ch}, ui.token, 200)
		if _, err := keyring.Get(config.Service, ch.Ref); err == nil {
			t.Fatal("orphaned credentials")
		}
	}
	if len(cfg().Channels) != 0 {
		t.Fatal("delete")
	}
}

func TestManagerPublicFiles(t *testing.T) {
	m := &manager{host: "127.0.0.1:12345"}
	handler := m.handler(os.DirFS("../.."))
	for _, path := range []string{"/LICENSE", "/THIRD_PARTY_NOTICES.txt", "/icons/NOTICE.txt", "/config.json", "/latest.json", "/go.mod"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "http://"+m.host+path, nil))
		if path == "/LICENSE" || strings.HasSuffix(path, ".txt") {
			if w.Code != http.StatusOK || w.Body.Len() == 0 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
				t.Errorf("cannot read %s (%d)", path, w.Code)
			}
		} else if w.Code != http.StatusNotFound {
			t.Errorf("unexpected public file %s", path)
		}
	}
}

type fakeDesktop struct {
	denied                 bool
	prompts, tests, alerts int
}

func (d *fakeDesktop) Check(request bool) error {
	if request {
		d.prompts++
	}
	if d.denied {
		return fmt.Errorf("权限已关闭")
	}
	return nil
}
func (d *fakeDesktop) Test() error           { d.tests++; return nil }
func (d *fakeDesktop) Notify(string, string) { d.alerts++ }

func TestLocalAlerts(t *testing.T) {
	s := config.New(t.TempDir())
	d := &fakeDesktop{denied: true}
	m := manager{store: s, local: d, alert: notify.WhenEnabled(s, d.Notify), host: "localhost", token: "session"}
	h := m.handler(os.DirFS("../.."))
	call := func(action string, enabled bool, want int) {
		t.Helper()
		cfg, _ := s.Load()
		b, _ := json.Marshal(config.Change{Revision: cfg.Revision, Action: action, LocalAlerts: enabled})
		req := httptest.NewRequest("POST", "http://localhost/api", bytes.NewReader(b))
		req.Header.Set("Origin", "http://localhost")
		req.Header.Set("X-Session", m.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatal(action, w.Code, w.Body.String())
		}
	}
	call("localAlerts", true, 400)
	call("localTest", false, 400)
	m.alert("", "")
	d.denied = false
	call("localAlerts", true, 200)
	call("localStatus", false, 200)
	call("localTest", false, 200)
	if s.Latest() != nil {
		t.Fatal("local test changed history")
	}
	call("test", false, 400)
	d.denied = true
	call("localAlerts", false, 200)
	call("test", false, 400)
	if d.prompts != 2 || d.tests != 1 || d.alerts != 1 {
		t.Fatal(d)
	}
}
