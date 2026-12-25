package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/zalando/go-keyring"

	"MaaNotify/internal/channel"
)

const Service = "MaaNotify"

var errKeys = errors.New("无法访问系统凭据库，请检查是否已解锁")

type Config struct {
	Rule        string           `json:"rule"`
	Channels    []channel.Config `json:"channels"`
	LocalAlerts bool             `json:"localAlerts"`
	Revision    string           `json:"revision"`
}

type Store struct {
	dir string
	mu  sync.Mutex
}

func New(dir string) *Store { return &Store{dir: dir} }

func unique() string {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func (s *Store) Load() (Config, error) {
	cfg := Config{Rule: "always", Channels: []channel.Config{}}
	b, err := os.ReadFile(filepath.Join(s.dir, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil || json.Unmarshal(b, &cfg) != nil {
		return cfg, errors.New("配置读取失败，请检查 config.json")
	}
	return cfg, nil
}

func (s *Store) write(file string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, ".save-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(s.dir, file))
}

// Unlock returns a copy with the secrets restored. Never persist that copy.
func Unlock(c channel.Config) (channel.Config, error) {
	if c.Ref == "" {
		return c, nil
	}
	val, err := keyring.Get(Service, c.Ref)
	var secrets map[string]string
	if err != nil || json.Unmarshal([]byte(val), &secrets) != nil {
		return c, errKeys
	}
	c.Values = maps.Clone(c.Values)
	maps.Copy(c.Values, secrets)
	return c, nil
}

type Change struct {
	Action      string         `json:"action"`
	LocalAlerts bool           `json:"localAlerts"`
	Revision    string         `json:"revision"`
	Rule        string         `json:"rule"`
	Channel     channel.Config `json:"channel"`
}

func (s *Store) Update(x Change) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	if cfg.Revision != x.Revision {
		return errors.New("配置已在其他窗口更改，请刷新页面")
	}
	idx := slices.IndexFunc(cfg.Channels, func(c channel.Config) bool { return c.ID == x.Channel.ID })
	var prev channel.Config
	if idx >= 0 {
		prev = cfg.Channels[idx]
	} else if x.Channel.ID != "" {
		return errors.New("找不到此渠道")
	}
	var discard, created string
	switch x.Action {
	case "localAlerts":
		cfg.LocalAlerts = x.LocalAlerts
	case "rule":
		if !slices.Contains([]string{"always", "failure", "success"}, x.Rule) {
			return channel.ErrConfig
		}
		cfg.Rule = x.Rule
	case "delete", "toggle":
		if idx < 0 {
			return channel.ErrConfig
		}
		if x.Action == "delete" {
			discard = prev.Ref
			cfg.Channels = slices.Delete(cfg.Channels, idx, idx+1)
		} else {
			cfg.Channels[idx].Enabled = x.Channel.Enabled
		}
	case "save":
		c := x.Channel
		c.Name = strings.TrimSpace(c.Name)
		if c.Values == nil {
			return channel.ErrConfig
		}
		if idx < 0 {
			c.ID = unique()
		} else {
			if c.Type != prev.Type {
				return channel.ErrConfig
			}
			if c.Values["preset"] == prev.Values["preset"] {
				full, err := Unlock(prev)
				if err != nil {
					return err
				}
				for _, k := range prev.Stored {
					if _, ok := c.Values[k]; !ok {
						if c.Values["server"] != prev.Values["server"] || c.Values["port"] != prev.Values["port"] || k == "headers" && c.Values["url"] != full.Values["url"] && c.Values["url"] != "" {
							return errors.New("更换服务器时请重新输入凭据和请求头")
						}
						c.Values[k] = full.Values[k]
					}
				}
			}
			discard = prev.Ref
		}
		clean, secrets, err := c.Split()
		if err != nil {
			return err
		}
		c.Values = clean
		c.Ref = ""
		c.Stored = nil
		if len(secrets) > 0 {
			for k := range secrets {
				c.Stored = append(c.Stored, k)
			}
			b, _ := json.Marshal(secrets)
			if len(b) > 2000 {
				return errors.New("凭据过长，请缩短请求头或密钥")
			}
			created = unique()
			if keyring.Set(Service, created, string(b)) != nil {
				return errKeys
			}
			c.Ref = created
		}
		if idx < 0 {
			cfg.Channels = append(cfg.Channels, c)
		} else {
			cfg.Channels[idx] = c
		}
	default:
		return channel.ErrConfig
	}
	cfg.Revision = unique()
	if err = s.write("config.json", cfg); err != nil {
		if created != "" {
			keyring.Delete(Service, created)
		}
		return errors.New("无法保存配置，请检查目录权限")
	}
	if discard != "" {
		if err := keyring.Delete(Service, discard); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return errors.New("配置已更新，但旧凭据未能清除，请检查系统凭据库")
		}
	}
	return nil
}
