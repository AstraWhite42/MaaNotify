package channel

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf16"
)

type serverChan struct {
	SendKey string `json:"send_key"`
}

var serverChan3 = regexp.MustCompile(`^sctp([0-9]+)t`)

func (c *serverChan) send(m Message) error {
	key := strings.TrimSpace(c.SendKey)
	if key == "" {
		return ErrConfig
	}
	base := "https://sctapi.ftqq.com/"
	if strings.HasPrefix(key, "sctp") {
		match := serverChan3.FindStringSubmatch(key)
		if match == nil {
			return ErrConfig
		}
		base = "https://" + match[1] + ".push.ft07.com/send/"
	}
	title := strings.NewReplacer("\r", "", "\n", "").Replace(m.Title)
	remaining := 32
	for index, r := range title {
		remaining -= utf16.RuneLen(r)
		if remaining < 0 {
			title = title[:index]
			break
		}
	}
	form := url.Values{"text": {title}, "desp": {m.Content}}
	var r struct{ Code *int }
	if err := m.post(base+url.PathEscape(key)+".send", form, nil, &r); err != nil {
		return err
	}
	if r.Code == nil || *r.Code != 0 {
		return errRejected
	}
	return nil
}
