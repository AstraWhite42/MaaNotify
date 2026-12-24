package channel

import (
	"strings"
)

type bark struct {
	Server  string `json:"server"`
	SendKey string `json:"send_key"`
}

func (c *bark) send(m Message) error {
	if missing(c.Server, c.SendKey) {
		return ErrConfig
	}
	body := map[string]string{
		"device_key": c.SendKey, "title": m.Title, "body": m.Content, "group": m.Project,
	}
	if m.Icon != "" {
		body["icon"] = m.Icon
	}
	var r struct{ Code int }
	if err := m.post(strings.TrimRight(c.Server, "/")+"/push", body, nil, &r); err != nil {
		return err
	}
	if r.Code != 200 {
		return errRejected
	}
	return nil
}
