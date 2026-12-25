package notify

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"MaaNotify/internal/channel"
	"MaaNotify/internal/config"
)

func send(r *config.Result, cfg config.Config, m channel.Message, id string) error {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	var targets []channel.Config
	for _, c := range cfg.Channels {
		if (id != "" && c.ID == id) || (id == "" && c.Enabled) {
			targets = append(targets, c)
		}
	}
	if len(targets) == 0 {
		return errors.New("请先启用一个通知渠道")
	}
	r.Items = make([]config.Delivery, len(targets))
	for i, c := range targets {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			start := time.Now()
			item := config.Delivery{Name: c.Name, Provider: c.Type}
			full, err := config.Unlock(c)
			if err == nil {
				err = full.Deliver(m)
				item.IconIncluded = err == nil && full.UsesIcon()
			}
			if err != nil {
				item.Error = err.Error()
			}
			item.DurationMS = time.Since(start).Milliseconds()
			r.Items[i] = item
		})
	}
	wg.Wait()
	return nil
}

type Alert func(title, message string)

// WhenEnabled also covers failures that happen before MXU returns a report.
func WhenEnabled(s *config.Store, alert Alert) Alert {
	return func(title, message string) {
		if cfg, err := s.Load(); err == nil && cfg.LocalAlerts {
			alert(title, message)
		}
	}
}

// Describe the delivery outcome only. Task names, channel names and errors
// may contain private information and should not appear on a lock screen.
func alertFailure(r config.Result, saved bool, alert Alert) {
	if alert == nil || r.Skipped {
		return
	}
	failed := 0
	for _, item := range r.Items {
		if item.Error != "" {
			failed++
		}
	}
	if failed == 0 {
		return
	}
	title := "通知发送失败"
	if r.Kind == "test" {
		title = "测试通知失败"
	}
	message := fmt.Sprintf("%d 个渠道中有 %d 个投递失败。", len(r.Items), failed)
	if len(r.Items) == 1 && r.Items[0].Provider == "" {
		message = "本次通知未能投递。"
		if r.Kind == "mxu" && r.Title == "" {
			message = "无法读取或确认 MXU 队列，通知未发送。"
		}
	}
	if saved {
		message += "请查看「最近发送 → 查看历史」。"
	} else {
		message += "本次发送历史未能保存。"
	}
	alert(title, message)
}

func record(s *config.Store, r *config.Result, start time.Time, err error, alert Alert) error {
	r.DurationMS = time.Since(start).Milliseconds()
	if err != nil && len(r.Items) == 0 {
		name := "MXU 调用"
		if r.Kind == "test" {
			name = "管理页测试"
		}
		r.Items = []config.Delivery{{Name: name, Error: err.Error()}}
	}
	saveErr := s.SaveLatest(*r)
	alertFailure(*r, saveErr == nil, alert)
	if saveErr != nil {
		return errors.Join(err, errors.New("未能保存发送历史，请检查配置目录或清空损坏的历史记录"))
	}
	return err
}

// SendTest targets one channel, or all enabled channels when id is empty.
func SendTest(s *config.Store, cfg config.Config, id string, alert Alert) (config.Result, error) {
	start := time.Now()
	m := channel.Message{Title: "[MaaNotify] 通知测试", Content: "收到这条消息，说明通知渠道已连通。", Project: config.Service}
	r := config.Result{At: start, Label: "测试通知", Kind: "test", Title: m.Title, Body: m.Content}
	err := send(&r, cfg, m, id)
	err = record(s, &r, start, err, alert)
	return r, err
}
