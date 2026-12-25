package notify

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"MaaNotify/internal/config"
	"MaaNotify/internal/mxu"
)

func TestRules(t *testing.T) {
	for _, tc := range []struct {
		report           mxu.Report
		success, failure bool
	}{
		{mxu.Report{}, true, true},
		{mxu.Report{Success: 1}, true, false},
		{mxu.Report{Success: 1, Failed: []string{"error"}}, false, true},
		{mxu.Report{Success: 1, Skipped: 1}, false, false},
		{mxu.Report{Cancelled: 1}, false, false},
	} {
		if !matches(tc.report, "always") || matches(tc.report, "success") != tc.success || matches(tc.report, "failure") != tc.failure {
			t.Error(tc)
		}
	}
}

func TestDispatchPreviewAndFailure(t *testing.T) {
	dir := t.TempDir()
	store := config.New(dir)
	if err := store.SaveLatest(config.Result{Label: "previous"}); err != nil {
		t.Fatal(err)
	}
	var fail atomic.Bool
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			http.Error(w, "private", 503)
			return
		}
		switch r.URL.Path {
		case "/api/maa/state":
			fmt.Fprint(w, `{"instances":{"one":{"is_running":true,"task_run_state":{"overall_status":"Running","current_task_index":0,"pending_task_ids":[1],"mappings":{"1":"send"},"statuses":{"send":"running"}}}}}`)
		case "/api/config/snapshot":
			fmt.Fprint(w, `{"config":{"instances":[{"id":"one","tasks":[{"id":"send","taskName":"__MXU_LAUNCH__","optionValues":{"__MXU_LAUNCH_OPTION__":{"values":{"program":"/demo/MaaNotify"}}}}]}]}}`)
		case "/api/interface":
			fmt.Fprint(w, `{"interface":{"name":"Example"}}`)
		case "/push":
			requests.Add(1)
			fmt.Fprint(w, `{"code":200}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	conf := fmt.Sprintf(`{"rule":"failure","channels":[{"id":"test","name":"test","type":"bark","enabled":true,"values":{"server":%q,"key":"local-only"}}]}`, srv.URL)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(conf), 0600); err != nil {
		t.Fatal(err)
	}
	var alerts []string
	opts := Options{Alert: func(title, body string) { alerts = append(alerts, title+body) }, Port: srv.Listener.Addr().(*net.TCPAddr).Port, Executable: "/demo/MaaNotify", DryRun: true}
	if err := Dispatch(store, opts); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	if err := Dispatch(store, opts); err == nil {
		t.Fatal("preview should fail")
	}
	if len(alerts) != 0 || store.Latest().Label != "previous" || requests.Load() != 0 {
		t.Fatal("preview modified delivery state")
	}
	opts.DryRun = false
	if err := Dispatch(store, opts); err == nil {
		t.Fatal("expected lookup failure")
	}
	if len(alerts) != 1 || !strings.Contains(alerts[0], "MXU") || strings.Contains(alerts[0], "private") {
		t.Fatal(alerts)
	}
	last := store.Latest()
	if last.Label != "未发送" || len(last.Items) != 1 || last.Items[0].Name != "MXU 调用" || !strings.Contains(last.Items[0].Error, fmt.Sprintf(":%d/api/maa/state", opts.Port)) || strings.Contains(last.Items[0].Error, "private") {
		t.Fatal(last)
	}
	fail.Store(false)
	if err := Dispatch(store, opts); err != nil || len(alerts) != 1 || requests.Load() != 1 || store.Latest().Label != "Example" {
		t.Fatal(err, requests.Load(), store.Latest())
	}
}
