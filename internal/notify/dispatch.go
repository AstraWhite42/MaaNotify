package notify

import (
	"fmt"
	"strings"
	"time"

	"MaaNotify/internal/channel"
	"MaaNotify/internal/config"
	"MaaNotify/internal/mxu"
)

func matches(r mxu.Report, rule string) bool {
	// A standalone notification doubles as an explicit connectivity test.
	if r.Success+len(r.Failed)+r.Cancelled+r.Skipped == 0 {
		return true
	}
	switch rule {
	case "failure":
		return len(r.Failed) > 0
	case "success":
		return len(r.Failed)+r.Cancelled+r.Skipped == 0
	default:
		return rule == "always"
	}
}

type Options struct {
	Executable string
	Port       int
	AutoPort   bool
	Instance   string
	DryRun     bool
	Alert      Alert
}

func Dispatch(s *config.Store, opts Options) (err error) {
	start := time.Now()
	out := config.Result{At: start, Kind: "mxu", Label: "未发送", AutoPort: opts.AutoPort, Port: opts.Port}
	if !opts.DryRun {
		defer func() { err = record(s, &out, start, err, opts.Alert) }()
	}
	var r mxu.Report
	if opts.AutoPort {
		r, err = mxu.Discover(opts.Executable, opts.Instance)
	} else {
		r, err = mxu.Read(opts.Executable, opts.Port, opts.Instance)
	}
	if err != nil {
		return err
	}
	title, body := r.Message(time.Now())
	if opts.DryRun {
		fmt.Println(title + "\n" + body)
		return nil
	}
	out.Port, out.Instance, out.Label = r.Port, r.Instance, r.Project
	out.Title, out.Body = title, body
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	out.Rule = cfg.Rule
	if !matches(r, cfg.Rule) {
		out.Skipped = true
		out.Label += " · 不符合发送条件，已跳过"
		return nil
	}
	m := channel.Message{Title: title, Content: body, Project: r.Project}
	for _, c := range cfg.Channels {
		if c.Enabled && c.UsesIcon() {
			m.Icon = r.Icon()
			break
		}
	}
	err = send(&out, cfg, m, "")
	if err != nil {
		return err
	}
	var failed []string
	for _, item := range out.Items {
		if item.Error != "" {
			failed = append(failed, item.Name)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("发送失败的渠道为 %s", strings.Join(failed, "、"))
	}
	return nil
}
