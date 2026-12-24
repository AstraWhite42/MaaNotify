package mxu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"syscall"
	"time"
)

var githubRepo = regexp.MustCompile(`(?i)^https://github\.com/([a-z0-9-]+/[a-z0-9_.-]+)/?$`)

func (p project) iconURLs() []string {
	// Optional metadata must not prevent an otherwise valid report.
	var icon, github string
	_ = json.Unmarshal(p.Interface.Icon, &icon)
	_ = json.Unmarshal(p.Interface.GitHub, &github)
	icon = strings.TrimSpace(icon)
	if key, ok := strings.CutPrefix(icon, "$"); ok {
		icon = strings.TrimSpace(p.Translations["zh_cn"][key])
		if icon == "" {
			icon = strings.TrimSpace(p.Translations["en_us"][key])
		}
	}
	if icon == "" || len(icon) > 1024 {
		return nil
	}
	if u, err := url.Parse(icon); err == nil && u.Scheme == "https" {
		host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		if u.User != nil || u.Fragment != "" || u.Port() != "" && u.Port() != "443" ||
			!strings.Contains(host, ".") || net.ParseIP(host) != nil ||
			strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") {
			return nil
		}
		return []string{u.String()}
	}

	match := githubRepo.FindStringSubmatch(strings.TrimSpace(github))
	if match == nil {
		return nil
	}
	repo := strings.TrimSuffix(match[1], ".git")
	if path.Clean(repo) != repo {
		return nil
	}
	// Some packages ship an ICO but publish a PNG separately.
	if strings.EqualFold(repo, "MAA1999/M9A") && icon == "logo.ico" {
		return []string{"https://1999.fan/images/m9a-logo_256x256.png"}
	}
	icon = strings.ReplaceAll(icon, `\`, "/")
	if strings.HasPrefix(icon, "/assets/") {
		icon = icon[1:]
	}
	icon = strings.TrimPrefix(icon, "./")
	if strings.HasPrefix(icon, "/") || strings.HasPrefix(icon, "~") ||
		strings.ContainsAny(icon, ":%?#") || path.Clean(icon) != icon || strings.HasPrefix(icon, "../") {
		return nil
	}
	switch strings.ToLower(path.Ext(icon)) {
	case ".png", ".jpg", ".jpeg":
	default:
		return nil
	}
	// Release packages often flatten the repository's assets directory.
	base := "https://cdn.jsdelivr.net/gh/" + repo + "@HEAD/"
	file := (&url.URL{Path: icon}).EscapedPath()
	if strings.HasPrefix(icon, "assets/") {
		return []string{base + file}
	}
	candidates := []string{base + "assets/" + file, base + file}
	if strings.EqualFold(repo, "MaaEnd/MaaEnd") && icon == "locales/MaaEnd-Tiny.png" {
		candidates[1] = "https://cdn.jsdelivr.net/gh/MaaEnd/MaaEnd@v2/assets/locales/MaaEnd-Tiny.png"
	}
	return candidates
}

// Keep the user's configured proxy. For direct icon requests, check the
// resolved IP at connect time, without changing delivery to local servers.
func iconClient() *http.Client {
	c := newClient()
	tr := http.DefaultTransport.(*http.Transport).Clone()
	dial := &net.Dialer{Control: func(_, addr string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(addr)
		ip := net.ParseIP(host)
		if err != nil || !ip.IsGlobalUnicast() || ip.IsPrivate() {
			return errors.New("invalid icon destination")
		}
		return nil
	}}
	direct := tr.Clone()
	direct.DialContext = dial.DialContext
	c.Transport = iconTransport{direct, tr}
	return c
}

type iconTransport struct{ direct, proxy *http.Transport }

func (t iconTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if proxy, err := http.ProxyFromEnvironment(req); err != nil {
		return nil, err
	} else if proxy != nil {
		return t.proxy.RoundTrip(req)
	}
	return t.direct.RoundTrip(req)
}

func resolveIcon(client *http.Client, urls []string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	for _, candidate := range urls {
		if ctx.Err() != nil {
			break
		}
		attempt, stop := context.WithTimeout(ctx, 2*time.Second)
		ok := validIcon(attempt, client, candidate)
		stop()
		if ok {
			return candidate
		}
	}
	return ""
}

func validIcon(ctx context.Context, client *http.Client, candidate string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, candidate, nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	const limit = 2 << 20
	if resp.StatusCode != http.StatusOK || resp.ContentLength > limit {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit {
		return false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width > 2048 || cfg.Height > 2048 {
		return false
	}
	_, _, err = image.Decode(bytes.NewReader(data))
	return err == nil
}

// Icon returns the first usable public image, or an empty string if none is available.
func (r Report) Icon() string {
	if len(r.iconURLs) == 0 {
		return ""
	}
	return resolveIcon(iconClient(), r.iconURLs)
}
