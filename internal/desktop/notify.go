// Package desktop posts best-effort alerts through the current user's desktop.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

const appID = "org.sourcepowered.maanotify"

var (
	errDisabled    = errors.New("请在系统通知设置中允许 MaaNotify 发送通知")
	errUnavailable = errors.New("本机通知服务不可用，请检查桌面环境和通知权限")
)

// Icon is the embedded PNG used by platforms without an application bundle.
type Icon []byte

// Check never prompts unless explicitly requested by the management page.
func (icon Icon) Check(request bool) error {
	return icon.run(request, "", "")
}

func (icon Icon) Test() error {
	return icon.run(false, "本机提醒测试 · "+time.Now().Format("15:04:05"), "当通知投递失败时，你会在这里收到提醒。")
}

func (icon Icon) Notify(title, message string) {
	if err := icon.run(false, title, message); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

// Bound even native calls that do not support cancellation. MXU may wait for exit.
func (icon Icon) run(request bool, title, message string) error {
	limit := 4 * time.Second
	if request {
		limit = time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- icon.post(ctx, request, title, message) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return errors.New("等待系统通知服务超时，请检查系统设置")
	}
}
