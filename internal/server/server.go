package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"sync/atomic"
	"time"

	"MaaNotify/internal/channel"
	"MaaNotify/internal/config"
	"MaaNotify/internal/notify"
)

type reminders interface {
	Check(request bool) error
	Test() error
	Notify(title, message string)
}

type manager struct {
	local                     reminders
	store                     *config.Store
	alert                     notify.Alert
	host, token, exe, version string
	expires                   atomic.Int64
}

func (m *manager) keep(d time.Duration) { m.expires.Store(time.Now().Add(d).Unix()) }

func (m *manager) handler(assets fs.FS) http.Handler {
	files, _ := fs.Sub(assets, "web")
	static := http.FileServer(http.FS(files))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
		if r.Host != m.host {
			http.Error(w, "Forbidden", 403)
			return
		}
		if r.URL.Path == "/LICENSE" || r.URL.Path == "/THIRD_PARTY_NOTICES.txt" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			http.ServeFileFS(w, r, assets, r.URL.Path[1:])
			return
		}
		if r.URL.Path != "/api" {
			static.ServeHTTP(w, r)
			return
		}
		if r.Method != "POST" || r.Header.Get("Origin") != "http://"+m.host || r.Header.Get("X-Session") != m.token {
			http.Error(w, "Forbidden", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var x config.Change
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&x) != nil {
			http.Error(w, "{}", 400)
			return
		}
		m.keep(3 * time.Minute)
		var err error
		switch x.Action {
		case "leave":
			m.keep(20 * time.Second)
		case "state":
			cfg, e := m.store.Load()
			if e != nil {
				err = e
				break
			}
			for i := range cfg.Channels {
				cfg.Channels[i].Ref = ""
			}
			json.NewEncoder(w).Encode(map[string]any{
				"config": cfg, "exe": m.exe, "version": m.version,
				"providers": channel.Providers, "presets": channel.Presets, "latest": m.store.Latest(),
			})
			return
		case "localAlerts", "localTest", "localStatus":
			cfg, e := m.store.Load()
			if e != nil {
				err = e
				break
			}
			if cfg.Revision != x.Revision {
				err = errors.New("配置已更改，请刷新页面")
				break
			}
			if x.Action == "localAlerts" {
				if x.LocalAlerts {
					err = m.local.Check(true)
				}
				if err == nil {
					err = m.store.Update(x)
				}
			} else if !cfg.LocalAlerts {
				err = errors.New("请先开启本机提醒")
			} else if x.Action == "localTest" {
				err = m.local.Test()
			} else {
				err = m.local.Check(false)
			}
		case "history":
			rows, e := m.store.History()
			json.NewEncoder(w).Encode(map[string]any{"rows": rows, "limit": config.HistoryLimit, "unreadable": e != nil})
			return
		case "clearHistory":
			if m.store.ClearHistory() != nil {
				err = errors.New("无法清空发送历史")
			}
		case "latest":
			json.NewEncoder(w).Encode(m.store.Latest())
			return
		case "test":
			cfg, e := m.store.Load()
			if e != nil {
				err = e
				break
			}
			if cfg.Revision != x.Revision {
				err = errors.New("请先刷新页面再测试")
				break
			}
			out, e := notify.SendTest(m.store, cfg, x.Channel.ID, m.alert)
			if e != nil {
				err = e
				break
			}
			json.NewEncoder(w).Encode(out)
			return
		default:
			err = m.store.Update(x)
		}
		if err != nil {
			w.WriteHeader(400)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		fmt.Fprint(w, "{}")
	})
}

func openPage(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Run()
}

// Run serves the management page on loopback until the browser session expires.
func Run(s *config.Store, exe, version string, assets fs.FS, local reminders) error {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer l.Close()
	m := &manager{store: s, local: local, alert: notify.WhenEnabled(s, local.Notify), host: l.Addr().String(), token: rand.Text(), exe: exe, version: version}
	m.keep(3 * time.Minute)
	srv := &http.Server{Handler: m.handler(assets), ReadTimeout: 8 * time.Second, IdleTimeout: 20 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	go func() {
		url := "http://" + m.host + "/#" + m.token
		if openPage(url) != nil {
			fmt.Fprintln(os.Stderr, "请在本机浏览器打开", url)
		}
	}()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			return err
		case now := <-ticker.C:
			if now.Unix() >= m.expires.Load() {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				return srv.Shutdown(ctx)
			}
		}
	}
}
