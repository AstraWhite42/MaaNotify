package mxu

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"
)

func launcher(id string) task {
	t := task{ID: id, Name: "__MXU_LAUNCH__"}
	t.Options.Launch.Values.Program = "/demo/MaaNotify"
	return t
}

func TestSelection(t *testing.T) {
	index := 0
	i := instance{Running: true, Run: run{Overall: "Running", Index: &index, Queue: []int64{8}, Mappings: map[int64]string{8: "send"}, Statuses: map[string]string{"send": "running"}}}
	st := states{Instances: map[string]instance{"a": i, "b": i}}
	var cfg snapshot
	for _, id := range []string{"a", "b"} {
		cfg.Config.Instances = append(cfg.Config.Instances, profile{ID: id, Name: "重复", Tasks: []task{launcher("send")}})
	}
	s := source{exe: "/demo/MaaNotify"}
	for _, name := range []string{"", "重复", "missing"} {
		s.selector = name
		if _, _, err := s.selectQueue(st, cfg); err == nil {
			t.Fatalf("accepted ambiguous or missing selector %q", name)
		}
	}
	s.selector = "b"
	if id, _, err := s.selectQueue(st, cfg); err != nil || id != "b" {
		t.Fatal(id, err)
	}
	i.Running = false
	st.Instances["b"] = i
	s.selector = ""
	if id, _, err := s.selectQueue(st, cfg); err != nil || id != "a" {
		t.Fatal(id, err)
	}
}

func TestQueueReport(t *testing.T) {
	index := 5
	r := run{Index: &index, Queue: []int64{1, 2, 3, 4, 5, 6, 7}, Mappings: map[int64]string{1: "a", 2: "prev", 3: "b", 4: "c", 5: "d", 6: "notice", 7: "later"}, Statuses: map[string]string{"a": "succeeded", "prev": "succeeded", "b": "failed", "c": "cancelled", "d": "skipped", "notice": "running", "later": "failed"}}
	tasks := map[string]task{"a": {Name: "Reward"}, "prev": launcher("prev"), "b": {Name: "Reward", Alias: "自定义名称"}, "c": {}, "d": {}}
	out, err := summarize(r, tasks, nil, "/demo/MaaNotify")
	if err != nil || out.Success != 1 || len(out.Failed) != 1 || out.Failed[0] != "自定义名称" || out.Cancelled != 1 || out.Skipped != 1 {
		t.Fatal(out, err)
	}
	r.Statuses["b"] = "pending"
	if _, err := summarize(r, tasks, nil, "/demo/MaaNotify"); err == nil {
		t.Fatal("accepted unfinished task")
	}
	r.Mappings[3] = "a"
	if _, err := summarize(r, tasks, nil, "/demo/MaaNotify"); err == nil {
		t.Fatal("accepted duplicate mapping")
	}
	delete(r.Mappings, 3)
	if _, err := summarize(r, tasks, nil, "/demo/MaaNotify"); err == nil {
		t.Fatal("accepted missing mapping")
	}
}

func TestReadMXU(t *testing.T) {
	for _, switched := range []bool{false, true} {
		count := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/maa/state":
				count++
				running := !switched || count == 1
				fmt.Fprintf(w, `{"instances":{"me":{"is_running":%t,"task_run_state":{"overall_status":"Running","current_task_index":1,"pending_task_ids":[3,4],"mappings":{"3":"a","4":"b"},"statuses":{"a":"failed","b":"running"}}}}}`, running)
			case "/api/config/snapshot":
				io.WriteString(w, `{"config":{"instances":[{"id":"me","tasks":[{"id":"a","taskName":"Reward"},{"id":"b","taskName":"__MXU_LAUNCH__","optionValues":{"__MXU_LAUNCH_OPTION__":{"values":{"program":"/demo/MaaNotify"}}}}]}]}}`)
			case "/api/interface":
				io.WriteString(w, `{"interface":{"github":"https://github.com/demo/project","icon":"assets/icon.png","task":[{"name":"Reward","label":"$reward"}]},"translations":{"zh_cn":{"reward":"日常奖励领取"}}}`)
			default:
				http.NotFound(w, r)
			}
		}))
		out, err := Read("/demo/MaaNotify", srv.Listener.Addr().(*net.TCPAddr).Port, "")
		srv.Close()
		if switched {
			if err == nil {
				t.Fatal("accepted stale queue")
			}
			continue
		}
		if len(out.iconURLs) != 1 || out.iconURLs[0] != "https://cdn.jsdelivr.net/gh/demo/project@HEAD/assets/icon.png" {
			t.Fatal(out.iconURLs)
		}
		title, body := out.Message(time.Unix(0, 0))
		if err != nil || !strings.Contains(title, "1 项失败") || !strings.Contains(body, "日常奖励领取") {
			t.Fatal(title, body, err)
		}
	}
}

func TestLauncherPath(t *testing.T) {
	item := launcher("send")
	if item.notifier("/other/MaaNotify") || item.notifier("/demo/maanotify") != (runtime.GOOS == "windows") {
		t.Fatal("unexpected executable path match")
	}
	item.Name = "Other"
	if item.notifier(testExe) {
		t.Fatal("accepted non-launch task")
	}
}
