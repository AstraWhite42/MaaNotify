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
}

func Dispatch(s *config.Store, opts Options) (err error) {
	// A launcher may report success for a nonzero exit. Keep failures before
	// delivery visible in the same place as per-channel outcomes.
	recordFailure := !opts.DryRun
	defer func() {
		if recordFailure && err != nil {
			_ = s.SaveLatest(config.Result{At: time.Now(), Label: "未发送", Items: []config.Delivery{{Name: "MXU 调用", Error: err.Error()}}})
		}
	}()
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
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	if !matches(r, cfg.Rule) {
		return s.SaveLatest(config.Result{At: time.Now(), Label: r.Project + " · 不符合发送条件，已跳过"})
	}
	m := channel.Message{Title: title, Content: body, Project: r.Project}
	for _, c := range cfg.Channels {
		if c.Enabled && c.UsesIcon() {
			m.Icon = r.Icon()
			break
		}
	}
	out, err := send(s, cfg, m, "", m.Project)
	if err != nil {
		return err
	}
	recordFailure = false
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
