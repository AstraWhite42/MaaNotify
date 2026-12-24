package channel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

var deliveryClient = &http.Client{
	Timeout:       sendTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func missing(values ...string) bool {
	for _, v := range values {
		if strings.TrimSpace(v) == "" {
			return true
		}
	}
	return false
}

// post accepts a JSON value or form data. A nil result means the API uses
// HTTP status alone to signal delivery.
func (m Message) post(endpoint string, body any, headers http.Header, result any) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ErrConfig
	}
	var data []byte
	contentType := "application/json; charset=utf-8"
	switch v := body.(type) {
	case url.Values:
		data = []byte(v.Encode())
		contentType = "application/x-www-form-urlencoded"
	case json.RawMessage:
		data = v
	default:
		data, err = json.Marshal(body)
		if err != nil {
			return ErrConfig
		}
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return ErrConfig
	}
	req.Header.Set("Content-Type", contentType)
	for k, values := range headers {
		req.Header[k] = values
	}
	client := m.client
	if client == nil {
		client = deliveryClient
	}
	resp, err := client.Do(req)
	if err != nil {
		// A url.Error includes the complete request URL, often containing a token.
		return errors.New("请求失败或超时")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP status %d", resp.StatusCode)
	}
	if result == nil {
		return nil
	}
	const maxSize = 1 << 20
	reply, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil || len(reply) > maxSize || json.Unmarshal(reply, result) != nil {
		return errRejected
	}
	return nil
}
