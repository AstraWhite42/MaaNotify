package mxu

import (
	"bytes"
	"context"
	_ "embed"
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
	"slices"
	"strings"
	"syscall"
	"time"
)

var githubRepo = regexp.MustCompile(`(?i)^https://github\.com/([a-z0-9-]+/[a-z0-9_.-]+)/?$`)

//go:embed icons.json
var iconMapJSON []byte

var projectIcons = loadProjectIcons()

func loadProjectIcons() map[string][]string {
	var mapping map[string][]string
	if json.Unmarshal(iconMapJSON, &mapping) != nil {
		return nil // A broken mapping must not prevent normal delivery.
	}
	icons := make(map[string][]string, len(mapping))
	for repo, sources := range mapping {
		icons[strings.ToLower(repo)] = sources
	}
	return icons
}

func githubRepository(github string) string {
	match := githubRepo.FindStringSubmatch(strings.TrimSpace(github))
	if match == nil {
		return ""
	}
	repo := match[1]
	if strings.HasSuffix(strings.ToLower(repo), ".git") {
		repo = repo[:len(repo)-len(".git")]
	}
	if path.Clean(repo) != repo {
		return ""
	}
	return repo
}

func publicIconURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Port() != "" && u.Port() != "443" {
		return ""
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if !strings.Contains(host, ".") || net.ParseIP(host) != nil ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") {
		return ""
	}
	return u.String()
}

func (p project) iconURLs() []string {
	// A project can have a public mapping even if its local icon is missing or an ICO.
	var github string
	_ = json.Unmarshal(p.Interface.GitHub, &github)
	repo := githubRepository(github)
	urls := slices.Clone(projectIcons[strings.ToLower(repo)])
	for _, candidate := range p.declaredIconURLs(repo) {
		if !slices.Contains(urls, candidate) {
			urls = append(urls, candidate)
		}
	}
	return urls
}

func (p project) declaredIconURLs(repo string) []string {
	var icon string
	_ = json.Unmarshal(p.Interface.Icon, &icon)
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
	if direct := publicIconURL(icon); direct != "" {
		return []string{direct}
	}
	if repo == "" {
		return nil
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
	deadline, _ := ctx.Deadline()
	for i, candidate := range urls {
		if ctx.Err() != nil {
			break
		}
		// Reserve time for later sources even if the preferred hosts time out.
		budget := time.Until(deadline) / time.Duration(len(urls)-i)
		attempt, stop := context.WithTimeout(ctx, min(2*time.Second, budget))
		ok := validIcon(attempt, client, candidate)
		stop()
		if ok {
			return candidate
		}
	}
	return ""
}

func validIcon(ctx context.Context, client *http.Client, candidate string) bool {
	if publicIconURL(candidate) == "" {
		return false
	}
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
