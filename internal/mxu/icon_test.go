package mxu

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestProjectIcons(t *testing.T) {
	const gh = "https://github.com/"
	for _, tt := range []struct{ repo, icon, first string }{
		{"", "https://img.example.org/p.png?v=3", "https://img.example.org/p.png?v=3"},
		{"", "https://img.example.org/a b.png", "https://img.example.org/a%20b.png"},
		{gh + "maa1999/m9a.GIT/", "logo.ico", "https://mirrorchyan.com/api/misc/static/project/M9A.png"},
		{gh + "Saratoga-Official/MRA", "", "https://mirrorchyan.com/api/misc/static/project/MaaJR.png"},
		{gh + "Witty36/MaaLYSK", "$unknown", "https://api.flowersink.com/img/MaaLYSK_logo.png"},
		{gh + "org/game", "/assets/logo/logo.png", "https://cdn.jsdelivr.net/gh/org/game@HEAD/assets/logo/logo.png"},
		{gh + "another/MaaEnd", "", ""},
		{"https://github.com.evil.example/MaaEnd/MaaEnd", "", ""},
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

func TestEmbeddedIconMap(t *testing.T) {
	var entries map[string][]string
	if err := json.Unmarshal(iconMapJSON, &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 || len(entries) != len(projectIcons) {
		t.Fatal("empty mapping or duplicate repository with different casing")
	}
	for repo, urls := range entries {
		if githubRepository("https://github.com/"+repo) != repo || len(urls) == 0 {
			t.Errorf("invalid mapping for %q", repo)
		}
		for i, u := range urls {
			if u == "" || publicIconURL(u) != u || slices.Contains(urls[:i], u) {
				t.Errorf("%s: invalid or duplicate URL %q", repo, u)
			}
		}
	}
}

func TestMappedIconPriority(t *testing.T) {
	const mirror = "https://mirrorchyan.com/api/misc/static/project/"
	const official = "https://maaend.com/MaaEnd-Tiny-512.png"
	const declared = "https://example.org/logo.png"
	for _, tc := range []struct {
		repo, icon string
		want       []string
	}{
		{"MaaEnd/MaaEnd", "locales/MaaEnd-Tiny.png", []string{
			mirror + "MaaEnd-Tiny-256.png", official,
			"https://cdn.jsdelivr.net/gh/MaaEnd/MaaEnd@HEAD/assets/locales/MaaEnd-Tiny.png",
			"https://cdn.jsdelivr.net/gh/MaaEnd/MaaEnd@v2/assets/locales/MaaEnd-Tiny.png",
		}},
		{"MaaEnd/MaaEnd", declared, []string{mirror + "MaaEnd-Tiny-256.png", official, declared}},
		{"MaaEnd/MaaEnd", official, []string{mirror + "MaaEnd-Tiny-256.png", official}},
		{"TanyaShue/MaaYYs", "/assets/logo/logo.png", []string{mirror + "MaaYYs.png", "https://cdn.jsdelivr.net/gh/TanyaShue/MaaYYs@HEAD/assets/logo/logo.png"}},
		{"MAA1999/M9A", "logo.ico", []string{mirror + "M9A.png", "https://1999.fan/images/m9a-logo_256x256.png"}},
	} {
		var p project
		p.Interface.GitHub, _ = json.Marshal("https://github.com/" + tc.repo)
		p.Interface.Icon, _ = json.Marshal(tc.icon)
		if got := p.iconURLs(); !slices.Equal(got, tc.want) {
			t.Errorf("%s %s: got %v, want %v", tc.repo, tc.icon, got, tc.want)
		}
	}
}

func TestMappedIconFallback(t *testing.T) {
	var p project
	p.Interface.GitHub = json.RawMessage(`"https://github.com/MaaEnd/MaaEnd"`)
	p.Interface.Icon = json.RawMessage(`"locales/MaaEnd-Tiny.png"`)
	urls := p.iconURLs()
	png, err := os.ReadFile("../../web/mark.png")
	if err != nil {
		t.Fatal(err)
	}
	for success := 0; success <= len(urls); success++ {
		var calls []string
		c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			if len(calls) == 0 {
				deadline, ok := r.Context().Deadline()
				if !ok || time.Until(deadline) > 1500*time.Millisecond {
					t.Error("no time reserved for fallback sources")
				}
			}
			calls = append(calls, r.URL.String())
			if len(calls)-1 != success {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("not an image"))}, nil
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(png))}, nil
		})}
		want := ""
		if success < len(urls) {
			want = urls[success]
		}
		got := resolveIcon(c, urls)
		if got != want || !slices.Equal(calls, urls[:min(success+1, len(urls))]) {
			t.Errorf("success index %d: got %q, requests %v", success, got, calls)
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
