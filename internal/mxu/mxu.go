package mxu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"time"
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

// Read matches the running custom program against the saved MXU task list.
func Read(exe string, port int, selector string) (Report, error) {
	s := source{client: newClient(), exe: exe, base: fmt.Sprintf("http://127.0.0.1:%d/api", port), selector: selector}
	return s.read()
}

type source struct {
	client              *http.Client
	base, exe, selector string
}

func (s source) get(ctx context.Context, path string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+path, nil)
	if err != nil {
		return errors.New("MXU 地址无效")
	}
	r, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("无法访问 MXU %s，请检查本机 Web 服务和端口", path)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("MXU %s 返回 HTTP %d", path, r.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(r.Body, 32<<20)).Decode(dst) != nil {
		return fmt.Errorf("无法解析 MXU %s", path)
	}
	return nil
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

// A saved MXU profile identifies the active launcher by its absolute executable
// path. Refuse ambiguous matches rather than guessing from the active tab.
func (s source) selectQueue(st states, cfg snapshot) (string, map[string]task, error) {
	var found string
	var tasks map[string]task
	matches := 0
	for _, p := range cfg.Config.Instances {
		if s.selector != "" && p.ID != s.selector && p.Name != s.selector {
			continue
		}
		matches++
		_, key, ok := st.Instances[p.ID].current()
		if !ok {
			continue
		}
		items := make(map[string]task)
		for _, t := range p.Tasks {
			items[t.ID] = t
		}
		if !items[key].notifier(s.exe) {
			continue
		}
		if found != "" {
			return "", nil, errors.New("多个实例同时调用通知，请用 -instance 指定唯一 ID")
		}
		found, tasks = p.ID, items
	}
	if s.selector != "" && matches > 1 {
		return "", nil, errors.New("实例名重复，请用 -instance 指定唯一 ID")
	}
	if found == "" {
		return "", nil, errors.New("未找到正在调用本程序的 MXU 任务，请核对实例、程序绝对路径和等待退出开关")
	}
	return found, tasks, nil
}

func (s source) read() (Report, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var st, check states
	var cfg snapshot
	if err := s.get(ctx, "/maa/state", &st); err != nil {
		return Report{}, err
	}
	if err := s.get(ctx, "/config/snapshot", &cfg); err != nil {
		return Report{}, err
	}
	id, tasks, err := s.selectQueue(st, cfg)
	if err != nil {
		return Report{}, err
	}
	i := st.Instances[id]
	var pi project
	if err := s.get(ctx, "/interface", &pi); err != nil {
		return Report{}, err
	}
	out, err := summarize(i.Run, tasks, pi.labels(), s.exe)
	if err != nil {
		return Report{}, err
	}
	if err := s.get(ctx, "/maa/state", &check); err != nil {
		return Report{}, err
	}
	first, key, _ := i.current()
	last, current, ok := check.Instances[id].current()
	if !ok || first != last || key != current {
		return Report{}, errors.New("读取期间队列已停止或切换")
	}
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
