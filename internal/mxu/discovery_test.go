package mxu

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const (
	testExe         = "/demo/MaaNotify"
	runningInstance = `{"is_running":true,"task_run_state":{"overall_status":"Running","current_task_index":1,"pending_task_ids":[7,8],"mappings":{"7":"prev","8":"send"},"statuses":{"prev":"failed","send":"running"}}}`
	launchProfile   = `{"id":"one","name":"daily","tasks":[{"id":"prev","taskName":"Reward"},{"id":"send","taskName":"__MXU_LAUNCH__","optionValues":{"__MXU_LAUNCH_OPTION__":{"values":{"program":"/demo/MaaNotify"}}}}]}`
	activeState     = `{"instances":{"one":` + runningInstance + `}}`
	activeSnapshot  = `{"config":{"instances":[` + launchProfile + `]}}`
	testInterface   = `{"interface":{"name":"Demo","task":[{"name":"Reward","label":"奖励"}]}}`
)

func listen(t *testing.T, fn http.HandlerFunc) int {
	t.Helper()
	s := httptest.NewServer(fn)
	t.Cleanup(s.Close)
	return s.Listener.Addr().(*net.TCPAddr).Port
}

type fakeMXU struct {
	state, snapshot, project, last string
	states, snapshots, projects    atomic.Int32
}

func (f *fakeMXU) serve(t *testing.T) int {
	return listen(t, func(w http.ResponseWriter, r *http.Request) {
		var body string
		switch r.URL.Path {
		case "/api/maa/state":
			body = f.state
			if f.states.Add(1) > 1 && f.last != "" {
				body = f.last
			}
		case "/api/config/snapshot":
			f.snapshots.Add(1)
			body = f.snapshot
		case "/api/interface":
			f.projects.Add(1)
			body = f.project
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
		if body == "" {
			http.Error(w, "private", 503)
			return
		}
		fmt.Fprint(w, body)
	})
}

func discover(ports ...int) (Report, error) {
	return readPorts(testExe, "", ports, 2*time.Second, 300*time.Millisecond)
}

func TestDiscoverySkipsStalledAndInvalidPorts(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		canceled := make(chan struct{}, 1)
		stalled := listen(t, func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
				canceled <- struct{}{}
			case <-time.After(3 * time.Second):
				t.Error("request not canceled")
			}
		})
		bad := &fakeMXU{state: "not-json"}
		good := &fakeMXU{state: activeState, snapshot: activeSnapshot, project: testInterface}
		ports := []int{stalled, bad.serve(t), good.serve(t)}
		if reverse {
			ports[0], ports[2] = ports[2], ports[0]
		}
		start := time.Now()
		out, err := discover(ports...)
		if err != nil || out.Project != "Demo" || out.Instance != "daily" || len(out.Failed) != 1 || out.Failed[0] != "奖励" {
			t.Fatal(out, err)
		}
		if time.Since(start) > 1500*time.Millisecond || good.states.Load() != 2 || good.snapshots.Load() != 1 || good.projects.Load() != 1 || bad.snapshots.Load() != 0 {
			t.Fatal("unexpected probe budget or request count")
		}
		select {
		case <-canceled:
		case <-time.After(time.Second):
			t.Fatal("timeout did not cancel request")
		}
	}
}

func TestPortIsolation(t *testing.T) {
	other := &fakeMXU{state: activeState, snapshot: strings.Replace(activeSnapshot, testExe, "/somewhere/else", 1)}
	a := other.serve(t)
	good := &fakeMXU{state: activeState, snapshot: activeSnapshot, project: testInterface}
	b := good.serve(t)
	if _, err := Read(testExe, a, ""); !errors.Is(err, errNoMatch) || good.states.Load() != 0 || !strings.Contains(err.Error(), "等待退出") {
		t.Fatal(err)
	}
	if out, err := discover(a, b); err != nil || out.Project != "Demo" || other.projects.Load() != 0 {
		t.Fatal(out, err)
	}

	another := &fakeMXU{state: activeState, snapshot: strings.Replace(activeSnapshot, "daily", "second", 1), project: testInterface}
	c := another.serve(t)
	for _, ports := range [][]int{{b, c}, {c, b}} {
		_, err := discover(ports...)
		if err == nil || !strings.Contains(err.Error(), "--port") || !strings.Contains(err.Error(), fmt.Sprint(b)) || !strings.Contains(err.Error(), fmt.Sprint(c)) {
			t.Fatal(err)
		}
	}
	if good.projects.Load() != 1 || another.projects.Load() != 0 {
		t.Fatal("read project before resolving ambiguity")
	}
	if out, err := readPorts(testExe, "second", []int{b, c}, time.Second, time.Second); err != nil || out.Instance != "second" {
		t.Fatal(out, err)
	}
	if _, err := Read(testExe, b, "one"); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoveryFailsClosed(t *testing.T) {
	two := `{"instances":{"one":` + runningInstance + `,"two":` + runningInstance + `}}`
	second := strings.Replace(launchProfile, `"one"`, `"two"`, 1)
	both := `{"config":{"instances":[` + launchProfile + "," + second + `]}}`
	for _, tc := range []struct{ name, state, snapshot, reason string }{
		{"snapshot failed", activeState, "", "HTTP 503"},
		{"snapshot empty", activeState, "{}", "无法核实"},
		{"missing active profile", activeState, strings.Replace(activeSnapshot, `"one"`, `"other"`, 1), "无法核实"},
		{"index outside queue", strings.Replace(activeState, `index":1`, `index":8`, 1), activeSnapshot, "/api/maa/state"},
		{"missing task", activeState, strings.Replace(activeSnapshot, `"send"`, `"other"`, 1), "无法核实"},
		{"multiple instances", two, both, "--instance"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			good := &fakeMXU{state: activeState, snapshot: activeSnapshot, project: testInterface}
			unknown := &fakeMXU{state: tc.state, snapshot: tc.snapshot}
			a, b := good.serve(t), unknown.serve(t)
			_, err := discover(a, b)
			if err == nil || !strings.Contains(err.Error(), tc.reason) || !strings.Contains(err.Error(), fmt.Sprint(b)) || strings.Contains(err.Error(), "private") || good.projects.Load() != 0 {
				t.Fatal(err)
			}
		})
	}
}

func TestNoReselectionAfterMatch(t *testing.T) {
	for _, tc := range []struct{ name, last, project, reason string }{
		{"project error", "", "", "/api/interface"},
		{"empty project", "", "{}", "/api/interface"},
		{"idle", `{"instances":{}}`, testInterface, "队列"},
		{"new instance", strings.Replace(activeState, "one", "two", 1), testInterface, "队列"},
		{"task ID", strings.NewReplacer("7,8", "7,9", `"8"`, `"9"`).Replace(activeState), testInterface, "队列"},
		{"task key", strings.ReplaceAll(activeState, "send", "other"), testInterface, "队列"},
		{"changed history", strings.Replace(activeState, "failed", "succeeded", 1), testInterface, "队列"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other := &fakeMXU{state: `{"instances":{}}`, last: activeState, snapshot: activeSnapshot, project: testInterface}
			target := &fakeMXU{state: activeState, snapshot: activeSnapshot, project: tc.project, last: tc.last}
			_, err := discover(other.serve(t), target.serve(t))
			if err == nil || !strings.Contains(err.Error(), tc.reason) || other.states.Load() != 1 || other.snapshots.Load() != 0 {
				t.Fatal(err)
			}
		})
	}
}

func TestProbeErrors(t *testing.T) {
	var redirected atomic.Int32
	target := listen(t, func(w http.ResponseWriter, r *http.Request) { redirected.Add(1) })
	redirect := listen(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, fmt.Sprintf("http://127.0.0.1:%d/private", target), 302)
	})
	tooLarge := listen(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(bodyLimit+1))
		w.WriteHeader(200)
	})
	invalid := &fakeMXU{state: "{}"}
	trailing := &fakeMXU{state: activeState + "private"}
	idle := &fakeMXU{state: `{"instances":{}}`}
	_, err := discover(redirect, tooLarge, invalid.serve(t), trailing.serve(t), idle.serve(t))
	if err == nil || redirected.Load() != 0 || strings.Contains(err.Error(), "private") {
		t.Fatal(err)
	}
	for _, part := range []string{"/api/maa/state", "HTTP 302", "32 MiB", "响应无效", "无匹配任务", "--port", "等待退出"} {
		if !strings.Contains(err.Error(), part) {
			t.Fatal(part, err)
		}
	}
}

func TestReadBudget(t *testing.T) {
	hang := func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			t.Error("request not canceled")
		}
	}
	a := listen(t, hang)
	b := listen(t, hang)
	_, err := readPorts(testExe, "", []int{a, b}, time.Second, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatal(err)
	}
	_, err = readPorts(testExe, "", []int{a}, 100*time.Millisecond, time.Second)
	if !errors.Is(err, errTimeout) || !strings.Contains(err.Error(), fmt.Sprintf("127.0.0.1:%d/api/maa/state", a)) {
		t.Fatal(err)
	}
	partial := listen(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/maa/state" {
			fmt.Fprint(w, activeState)
			return
		}
		hang(w, r)
	})
	_, err = readPorts(testExe, "", []int{partial}, 200*time.Millisecond, time.Second)
	if !errors.Is(err, errTimeout) || !strings.Contains(err.Error(), "/api/config/snapshot") {
		t.Fatal(err)
	}
}

func TestConnectionRefused(t *testing.T) {
	for _, code := range []syscall.Errno{syscall.ECONNREFUSED, 10061} {
		if !errors.Is(requestError(&net.OpError{Op: "dial", Err: code}), errRefused) {
			t.Error("expected refusal", code)
		}
	}
}
