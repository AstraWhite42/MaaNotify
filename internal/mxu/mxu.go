package mxu

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
)

type run struct {
	Queue    []int64           `json:"pending_task_ids"`
	Index    *int              `json:"current_task_index"`
	Overall  string            `json:"overall_status"`
	Mappings map[int64]string  `json:"mappings"`
	Statuses map[string]string `json:"statuses"`
}

type instance struct {
	Running bool `json:"is_running"`
	Run     run  `json:"task_run_state"`
}

type states struct {
	Instances map[string]instance `json:"instances"`
}

// Only decode task identity and the program path. Other options may contain secrets.
type task struct {
	ID      string `json:"id"`
	Name    string `json:"taskName"`
	Alias   string `json:"customName"`
	Options struct {
		Launch struct {
			Values struct {
				Program string `json:"program"`
			} `json:"values"`
		} `json:"__MXU_LAUNCH_OPTION__"`
	} `json:"optionValues"`
}

type profile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Tasks []task `json:"tasks"`
}

type snapshot struct {
	Config struct {
		Instances []profile `json:"instances"`
	} `json:"config"`
}

type project struct {
	Interface struct {
		Name   string                         `json:"name"`
		Icon   json.RawMessage                `json:"icon"`
		GitHub json.RawMessage                `json:"github"`
		Tasks  []struct{ Name, Label string } `json:"task"`
	} `json:"interface"`
	Translations map[string]map[string]string `json:"translations"`
}

func (p *project) labels() map[string]string {
	names := make(map[string]string)
	for _, t := range p.Interface.Tasks {
		label := t.Label
		if key, ok := strings.CutPrefix(label, "$"); ok {
			label = p.Translations["zh_cn"][key]
		}
		if label != "" {
			names[t.Name] = label
		}
	}
	return names
}

func (t task) notifier(exe string) bool {
	if t.Name != "__MXU_LAUNCH__" {
		return false
	}
	path := filepath.Clean(t.Options.Launch.Values.Program)
	exe = filepath.Clean(exe)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(path, exe)
	}
	return path == exe
}

func newClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (i instance) current() (int64, string, bool) {
	r := i.Run
	if !i.Running || r.Overall != "Running" || r.Index == nil || *r.Index < 0 || *r.Index >= len(r.Queue) {
		return 0, "", false
	}
	id := r.Queue[*r.Index]
	key := r.Mappings[id]
	return id, key, key != "" && r.Statuses[key] == "running"
}

var (
	errNoMatch      = errors.New("无匹配任务")
	errInvalidState = errors.New("无法核实运行中任务的索引、映射或状态")
	errUnverified   = errors.New("无法核实正在运行的实例或任务")
	errAmbiguous    = errors.New("多个实例匹配或实例名重复，请用 --instance 指定唯一 ID")
)

// A missing running profile or task is inconclusive, unlike a known task
// that launches another program. An inconclusive result must block delivery.
func (s source) selectQueue(st states, cfg snapshot) (string, map[string]task, error) {
	profiles := make(map[string]profile)
	matches := 0
	for _, p := range cfg.Config.Instances {
		if _, exists := profiles[p.ID]; exists || p.ID == "" {
			return "", nil, errUnverified
		}
		profiles[p.ID] = p
		if s.selector != "" && (p.ID == s.selector || p.Name == s.selector) {
			matches++
		}
	}
	if matches > 1 {
		return "", nil, errAmbiguous
	}
	var found string
	var tasks map[string]task
	for id, i := range st.Instances {
		if !i.Running {
			continue
		}
		p, ok := profiles[id]
		if !ok {
			return "", nil, errUnverified
		}
		if s.selector != "" && p.ID != s.selector && p.Name != s.selector {
			continue
		}
		_, key, ok := i.current()
		if !ok {
			return "", nil, errInvalidState
		}
		items := make(map[string]task)
		for _, t := range p.Tasks {
			if _, exists := items[t.ID]; exists {
				return "", nil, errUnverified
			}
			items[t.ID] = t
		}
		t := items[key]
		if t.Name == "" || (t.Name == "__MXU_LAUNCH__" && t.Options.Launch.Values.Program == "") {
			return "", nil, errUnverified
		}
		if !t.notifier(s.exe) {
			continue
		}
		if found != "" {
			return "", nil, errAmbiguous
		}
		found, tasks = id, items
	}
	if found == "" {
		return "", nil, errNoMatch
	}
	return found, tasks, nil
}

func (s source) report(ctx context.Context, st states, cfg snapshot, id string, tasks map[string]task) (Report, error) {
	i := st.Instances[id]
	var pi project
	if err := s.get(ctx, "/interface", &pi); err != nil {
		return Report{}, s.failure("/interface", err)
	}
	if pi.Interface.Name == "" && pi.Interface.Tasks == nil {
		return Report{}, s.failure("/interface", errInvalid)
	}
	out, err := summarize(i.Run, tasks, pi.labels(), s.exe)
	if err != nil {
		return Report{}, s.failure("/maa/state", err)
	}
	var check states
	if err := s.get(ctx, "/maa/state", &check); err != nil {
		return Report{}, s.failure("/maa/state", err)
	}
	confirmed, _, err := s.selectQueue(check, cfg)
	if err != nil || confirmed != id || !sameQueue(i.Run, check.Instances[id].Run) {
		return Report{}, s.failure("/maa/state", errors.New("读取期间队列已停止、切换或出现歧义"))
	}
	out.Port = s.port
	out.iconURLs = pi.iconURLs()
	out.Project = strings.TrimSpace(pi.Interface.Name)
	if out.Project == "" {
		out.Project = "MXU"
	}
	for _, p := range cfg.Config.Instances {
		if p.ID == id {
			out.Instance = p.Name
		}
	}
	return out, nil
}

// Only the prefix through this launcher contributes to this notification.
func sameQueue(a, b run) bool {
	if *a.Index != *b.Index {
		return false
	}
	for n, id := range a.Queue[:*a.Index+1] {
		key := a.Mappings[id]
		if b.Queue[n] != id || b.Mappings[id] != key || b.Statuses[key] != a.Statuses[key] {
			return false
		}
	}
	return true
}
