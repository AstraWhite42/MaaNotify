package notify

import (
	"errors"
	"sync"
	"time"

	"MaaNotify/internal/channel"
	"MaaNotify/internal/config"
)

func send(s *config.Store, cfg config.Config, m channel.Message, id, label string) (config.Result, error) {
	r := config.Result{At: time.Now(), Label: label}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	var targets []channel.Config
	for _, c := range cfg.Channels {
		if (id != "" && c.ID == id) || (id == "" && c.Enabled) {
			targets = append(targets, c)
		}
	}
	if len(targets) == 0 {
		return r, errors.New("请先启用一个通知渠道")
	}
	r.Items = make([]config.Delivery, len(targets))
	for i, c := range targets {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			item := config.Delivery{Name: c.Name}
			full, err := config.Unlock(c)
			if err == nil {
				err = full.Deliver(m)
				item.IconIncluded = err == nil && m.Icon != "" && full.UsesIcon()
			}
			if err != nil {
				item.Error = err.Error()
			}
			r.Items[i] = item
		})
	}
	wg.Wait()
	if err := s.SaveLatest(r); err != nil {
		return r, errors.New("发送已结束，但最近结果未能保存")
	}
	return r, nil
}

// SendTest targets one channel, or all enabled channels when id is empty.
func SendTest(s *config.Store, cfg config.Config, id string) (config.Result, error) {
	m := channel.Message{Title: "[MaaNotify] 通知测试", Content: "收到这条消息，说明通知渠道已连通。\n" + time.Now().Format(time.DateTime), Project: config.Service}
	return send(s, cfg, m, id, "测试通知")
}
