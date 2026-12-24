package channel

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestBark(t *testing.T) {
	for _, tc := range []struct {
		httpCode int
		body     string
		ok       bool
	}{{200, `{"code":200}`, true}, {200, `{"code":400,"message":"test-token"}`, false}, {403, `{"code":200}`, false}, {200, "invalid", false}} {
		client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			var fields map[string]string
			if r.URL.String() != "https://api.day.app/push" || r.Method != "POST" || json.NewDecoder(r.Body).Decode(&fields) != nil || fields["device_key"] != "test-token" || fields["title"] != "title" || fields["body"] != "body" {
				t.Error("bad Bark request")
			}
			return &http.Response{StatusCode: tc.httpCode, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		err := (&bark{"https://api.day.app", "test-token"}).send(Message{Title: "title", Content: "body", Project: "Demo", client: client})
		if (err == nil) != tc.ok || err != nil && strings.Contains(err.Error(), "test-token") {
			t.Fatal("wrong result or unredacted error")
		}
	}
}
