package channel

import (
	"net/url"
	"strings"
)

type qmsg struct {
	Server string `json:"server"`
	Key    string `json:"key"`
	User   string `json:"user"`
	Bot    string `json:"bot"`
}

func (c *qmsg) send(m Message) error {
	if missing(c.Server, c.Key) {
		return ErrConfig
	}
	body := map[string]string{"msg": m.Content, "qq": c.User, "bot": c.Bot}
	var r struct{ Success bool }
	if err := m.post(strings.TrimRight(c.Server, "/")+"/jsend/"+url.PathEscape(c.Key), body, nil, &r); err != nil {
		return err
	}
	if !r.Success {
		return errRejected
	}
	return nil
}
