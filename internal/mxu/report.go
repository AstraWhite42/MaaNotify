package mxu

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type Report struct {
	Port      int
	Project   string
	iconURLs  []string
	Instance  string
	Success   int
	Failed    []string
	Cancelled int
	Skipped   int
}

func summarize(r run, tasks map[string]task, labels map[string]string, exe string) (Report, error) {
	var out Report
	seen := make(map[string]bool)
	for n, id := range r.Queue[:*r.Index+1] {
		key := r.Mappings[id]
		if key == "" || seen[key] {
			return Report{}, errors.New("任务映射缺失或重复，无法确认执行结果")
		}
		seen[key] = true
		if n == *r.Index {
			break
		}
		t, ok := tasks[key]
		if !ok {
			return Report{}, errors.New("队列与保存的任务列表不匹配")
		}
		if t.notifier(exe) {
			continue
		}
		switch r.Statuses[key] {
		case "succeeded":
			out.Success++
		case "failed":
			name := strings.TrimSpace(t.Alias)
			if name == "" {
				name = labels[t.Name]
			}
			if name == "" {
				name = t.Name
			}
			if name == "" {
				name = "未命名任务"
			}
			out.Failed = append(out.Failed, strings.Join(strings.Fields(name), " "))
		case "cancelled":
			out.Cancelled++
		case "skipped":
			out.Skipped++
		default:
			return Report{}, errors.New("前序任务状态不确定，未发送通知")
		}
	}
	return out, nil
}

func (r Report) Message(now time.Time) (string, string) {
	when := now.Format(time.DateTime)
	prefix := "[" + r.Project + "] "
	if r.Instance != "" {
		when += " · " + r.Instance
	}
	if r.Success+len(r.Failed)+r.Cancelled+r.Skipped == 0 {
		return prefix + "外部通知测试", fmt.Sprintf("MXU 自定义程序调用成功。\n%s", when)
	}
	title := prefix + fmt.Sprintf("已顺利完成 %d 项任务", r.Success)
	body := fmt.Sprintf("本轮已成功 %d 项，失败 %d 项。", r.Success, len(r.Failed))
	if r.Cancelled+r.Skipped > 0 {
		title = prefix + "前序任务部分未执行完毕"
		body += fmt.Sprintf("\n取消 %d 项，跳过 %d 项。", r.Cancelled, r.Skipped)
	}
	if len(r.Failed) > 0 {
		title = prefix + fmt.Sprintf("前序任务中有 %d 项失败", len(r.Failed))
		body += "\n失败任务：" + strings.Join(r.Failed, "、")
	}
	return title, body + "\n" + when
}
