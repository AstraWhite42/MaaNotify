package mxu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	defaultPort = 12701
	// MXU tries its configured port and the next nine ports.
	portCount    = 10
	readTimeout  = 5 * time.Second
	stateTimeout = time.Second
	bodyLimit    = 32 << 20
)

var (
	errInvalid  = errors.New("响应无效")
	errTimeout  = errors.New("请求超时")
	errRefused  = errors.New("连接被拒绝")
	errOversize = errors.New("响应超过 32 MiB")
)

type source struct {
	client        *http.Client
	port          int
	exe, selector string
}

func (s source) failure(path string, reason error) error {
	return fmt.Errorf("MXU 127.0.0.1:%d/api%s %w", s.port, path, reason)
}

func requestError(err error) error {
	var network net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return errTimeout
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.Errno(10061)): // WSAECONNREFUSED
		return errRefused
	default:
		return errors.New("请求失败")
	}
}

func (s source) get(ctx context.Context, path string, dst any) error {
	url := fmt.Sprintf("http://127.0.0.1:%d/api%s", s.port, path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return errors.New("地址无效")
	}
	r, err := s.client.Do(req)
	if err != nil {
		return requestError(err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("返回 HTTP %d", r.StatusCode)
	}
	if r.ContentLength > bodyLimit {
		return errOversize
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, bodyLimit+1))
	if err != nil {
		return requestError(err)
	}
	if len(body) > bodyLimit {
		return errOversize
	}
	if json.Unmarshal(body, dst) != nil {
		return errInvalid
	}
	if ctx.Err() != nil {
		return errTimeout
	}
	return nil
}

// Read never tries a different port, including when the caller specifies 12701.
func Read(exe string, port int, selector string) (Report, error) {
	return readPorts(exe, selector, []int{port}, readTimeout, readTimeout)
}

// Discover matches the active launcher across MXU's default fallback range.
func Discover(exe, selector string) (Report, error) {
	ports := make([]int, portCount)
	for i := range ports {
		ports[i] = defaultPort + i
	}
	return readPorts(exe, selector, ports, readTimeout, stateTimeout)
}

type probe struct {
	source
	state states
	err   error
}

func (p *probe) inspect(ctx context.Context) {
	p.err = p.get(ctx, "/maa/state", &p.state)
	if p.err != nil {
		return
	}
	if p.state.Instances == nil {
		p.err = errInvalid
		return
	}
	for _, i := range p.state.Instances {
		if i.Running {
			return
		}
	}
	p.err = errNoMatch
}

const portHint = "请从 MXU 最新启动日志确认实际监听端口，用 send --port <端口> 指定"
const matchHint = "请核对 --instance、程序绝对路径和「等待退出」开关"

func readPorts(exe, selector string, ports []int, timeout, initial time.Duration) (Report, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	client := newClient()
	client.Transport = &http.Transport{Proxy: nil}
	defer client.CloseIdleConnections()

	// Only initial state reads can time out independently. Once a running
	// instance is known, a failed snapshot is not evidence of a non-match.
	probes := make([]probe, len(ports))
	first, stop := context.WithTimeout(ctx, initial)
	var wg sync.WaitGroup
	for n, port := range ports {
		p := &probes[n]
		p.source = source{client: client, port: port, exe: exe, selector: selector}
		wg.Go(func() { p.inspect(first) })
	}
	wg.Wait()
	stop()

	var selected *probe
	var cfg snapshot
	var id string
	var tasks map[string]task
	for n := range probes {
		p := &probes[n]
		if p.err != nil {
			continue
		}
		var saved snapshot
		if err := p.get(ctx, "/config/snapshot", &saved); err != nil {
			return Report{}, fmt.Errorf("%w。无法核实活动实例，%s", p.failure("/config/snapshot", err), portHint)
		}
		key, items, err := p.selectQueue(p.state, saved)
		if errors.Is(err, errNoMatch) {
			p.err = err
			continue
		}
		if err != nil {
			path := "/config/snapshot"
			if errors.Is(err, errInvalidState) {
				path = "/maa/state"
			}
			return Report{}, fmt.Errorf("%w。%s", p.failure(path, err), portHint)
		}
		if selected != nil {
			return Report{}, fmt.Errorf("MXU 端口 %d 和 %d 均有匹配任务，%s，必要时加 --instance", selected.port, p.port, portHint)
		}
		selected, cfg, id, tasks = p, saved, key, items
	}
	if selected == nil {
		return Report{}, noTarget(probes)
	}
	out, err := selected.report(ctx, selected.state, cfg, id, tasks)
	if err != nil {
		return Report{}, fmt.Errorf("%w。请确认 MXU 当前队列与已保存的任务一致，再重新运行", err)
	}
	return out, nil
}

func noTarget(probes []probe) error {
	if len(probes) == 1 {
		p := probes[0]
		if errors.Is(p.err, errNoMatch) {
			return fmt.Errorf("MXU 端口 %d %w，%s", p.port, errNoMatch, matchHint)
		}
		return fmt.Errorf("%w。%s", p.failure("/maa/state", p.err), portHint)
	}
	// Group common failures to keep the last-result message readable.
	hint := portHint
	var reasons []string
	byReason := make(map[string][]string)
	for _, p := range probes {
		if errors.Is(p.err, errNoMatch) {
			hint = matchHint + "。" + portHint
		}
		reason := p.err.Error()
		if byReason[reason] == nil {
			reasons = append(reasons, reason)
		}
		byReason[reason] = append(byReason[reason], strconv.Itoa(p.port))
	}
	var parts []string
	for _, reason := range reasons {
		parts = append(parts, strings.Join(byReason[reason], "、")+" "+reason)
	}
	return fmt.Errorf("MXU 本机 /api/maa/state 未找到调用任务（%s）。%s", strings.Join(parts, "，"), hint)
}
