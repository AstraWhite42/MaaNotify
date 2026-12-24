package mxu

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"testing"
)

func TestProjectIcons(t *testing.T) {
	const gh = "https://github.com/"
	for _, tt := range []struct{ repo, icon, first string }{
		{"", "https://img.example.org/p.png?v=3", "https://img.example.org/p.png?v=3"},
		{gh + "MaaEnd/MaaEnd", "locales/MaaEnd-Tiny.png", "https://cdn.jsdelivr.net/gh/MaaEnd/MaaEnd@HEAD/assets/locales/MaaEnd-Tiny.png"},
		{gh + "MAA1999/M9A", "logo.ico", "https://1999.fan/images/m9a-logo_256x256.png"},
		{gh + "TanyaShue/MaaYYs", "/assets/logo/logo.png", "https://cdn.jsdelivr.net/gh/TanyaShue/MaaYYs@HEAD/assets/logo/logo.png"},
		{gh + "org/game.git", "$logo", "https://cdn.jsdelivr.net/gh/org/game@HEAD/assets/app%20logo.jpg"},
		{gh + "org/game", "./icons\\game.png", "https://cdn.jsdelivr.net/gh/org/game@HEAD/assets/icons/game.png"},
		{gh + "org/game", "", ""},
		{gh + "org/game", "../../user.png", ""},
		{gh + "org/game", "C:\\local\\user.png", ""},
		{gh + "org/game", "/Users/test/photo.jpg", ""},
		{gh + "org/game", "https://test:secret@host.example/icon.png", ""},
		{gh + "org/game", "https://127.0.0.1/icon.png", ""},
		{gh + "org/game", "http://img.example.org/game.png", ""},
		{gh + "org/game", "data:image/png;base64,AA", ""},
		{gh + "org/game", "$unknown", ""},
		{"https://github.com.evil.example/org/game", "a.png", ""},
	} {
		var p project
		p.Interface.GitHub, _ = json.Marshal(tt.repo)
		p.Interface.Icon, _ = json.Marshal(tt.icon)
		p.Translations = map[string]map[string]string{"en_us": {"logo": "app logo.jpg"}}
		got := p.iconURLs()
		if tt.first == "" && len(got) != 0 || tt.first != "" && (len(got) == 0 || got[0] != tt.first) {
			t.Errorf("%s %s: %v", tt.repo, tt.icon, got)
		}
	}
}

func TestIconValidation(t *testing.T) {
	png, err := os.ReadFile("../../web/mark.png")
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.URL.Path)
		if r.Method != "GET" || r.Body != nil || len(r.Header) > 0 {
			t.Error("unexpected data in image request")
		}
		code, body := 200, png
		switch r.URL.Path {
		case "/404":
			code = 404
		case "/html":
			body = []byte("<html>")
		case "/partial":
			body = png[:64]
		case "/large":
			body = make([]byte, 2<<20+1)
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	base := "https://images.example.org"
	urls := []string{base + "/404", base + "/html", base + "/partial", base + "/large"}
	if resolveIcon(c, urls) != "" {
		t.Fatal("invalid icon accepted")
	}
	calls = nil
	if got := resolveIcon(c, append(urls[:1], base+"/ok", base+"/extra")); got != base+"/ok" || !slices.Equal(calls, []string{"/404", "/ok"}) {
		t.Fatal(got, calls)
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
