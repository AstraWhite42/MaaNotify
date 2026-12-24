package channel

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"strconv"
	"time"
)

type dingTalk struct {
	AccessToken string `json:"access_token"`
	Secret      string `json:"secret"`
}

// The optional robot signature covers the Unix timestamp in milliseconds,
// a line feed and the signing secret, before URL encoding.
func (c *dingTalk) endpoint(now time.Time) string {
	q := url.Values{"access_token": {c.AccessToken}}
	if c.Secret != "" {
		stamp := strconv.FormatInt(now.UnixMilli(), 10)
		mac := hmac.New(sha256.New, []byte(c.Secret))
		mac.Write([]byte(stamp + "\n" + c.Secret))
		q.Set("timestamp", stamp)
		q.Set("sign", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	}
	return "https://oapi.dingtalk.com/robot/send?" + q.Encode()
}

func (c *dingTalk) send(m Message) error {
	if missing(c.AccessToken) {
		return ErrConfig
	}
	body := map[string]any{"msgtype": "text", "text": map[string]string{"content": m.Title + ": " + m.Content}}
	var r struct{ ErrCode *int }
	if err := m.post(c.endpoint(time.Now()), body, nil, &r); err != nil {
		return err
	}
	if r.ErrCode == nil || *r.ErrCode != 0 {
		return errRejected
	}
	return nil
}
