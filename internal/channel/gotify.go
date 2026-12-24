package channel

import (
	"net/http"
	"strings"
)

type gotify struct {
	Server string `json:"server"`
	Token  string `json:"token"`
}

func (c *gotify) send(m Message) error {
	if missing(c.Server, c.Token) {
		return ErrConfig
	}
	body := map[string]string{"title": m.Title, "message": m.Content}
	var r struct{ ID *int64 }
	if err := m.post(strings.TrimRight(c.Server, "/")+"/message", body, http.Header{"X-Gotify-Key": {c.Token}}, &r); err != nil {
		return err
	}
	if r.ID == nil {
		return errRejected
	}
	return nil
}
