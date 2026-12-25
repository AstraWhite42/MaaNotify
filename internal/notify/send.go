package notify

import (
	"errors"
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

func record(s *config.Store, r *config.Result, start time.Time, err error) error {
	r.DurationMS = time.Since(start).Milliseconds()
	if err != nil && len(r.Items) == 0 {
		name := "MXU 调用"
		if r.Kind == "test" {
			name = "管理页测试"
		}
		r.Items = []config.Delivery{{Name: name, Error: err.Error()}}
	}
	if saveErr := s.SaveLatest(*r); saveErr != nil {
		return errors.Join(err, errors.New("未能保存发送历史，请检查配置目录或清空损坏的历史记录"))
	}
	return err
}

// SendTest targets one channel, or all enabled channels when id is empty.
func SendTest(s *config.Store, cfg config.Config, id string) (config.Result, error) {
	start := time.Now()
	m := channel.Message{Title: "[MaaNotify] 通知测试", Content: "收到这条消息，说明通知渠道已连通。", Project: config.Service}
	r := config.Result{At: start, Label: "测试通知", Kind: "test", Title: m.Title, Body: m.Content}
	err := send(&r, cfg, m, id)
	err = record(s, &r, start, err)
	return r, err
}
