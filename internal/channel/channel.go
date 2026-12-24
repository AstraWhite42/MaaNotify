package channel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Message struct {
	Title, Content, Project, Icon string
	client                        *http.Client
}

// Pin the public image so existing builds keep working if the repository layout changes.
const defaultIconURL = "https://cdn.jsdelivr.net/gh/AstraWhite42/MaaNotify@f408c1865a2c73643d9d175b8924ac72722e9f05/web/mark.png"

func (m Message) iconURL() string {
	if m.Icon != "" {
		return m.Icon
	}
	return defaultIconURL
}

const sendTimeout = 12 * time.Second

var ErrConfig = errors.New("渠道信息不完整或格式错误")
var errRejected = errors.New("服务未确认接收，请检查渠道凭据")

type Config struct {
	ID      string            `json:"id"`
	Type    string            `json:"type"`
	Name    string            `json:"name"`
	Enabled bool              `json:"enabled"`
	Values  map[string]string `json:"values"`
	Stored  []string          `json:"stored,omitempty"`
	Ref     string            `json:"ref,omitempty"`
}

func fieldsFor(list []provider, id string) []field {
	for _, p := range list {
		if p.ID == id {
			return p.Fields
		}
	}
	return nil
}

// Split validates the channel and separates public fields from credentials.
func (c Config) Split() (map[string]string, map[string]string, error) {
	fields := fieldsFor(Providers, c.Type)
	if fields == nil || strings.TrimSpace(c.Name) == "" || len([]rune(c.Name)) > 64 {
		return nil, nil, ErrConfig
	}
	if c.Type == "webhook" {
		extra := fieldsFor(Presets, c.Values["preset"])
		if extra == nil {
			return nil, nil, ErrConfig
		}
		fields = append(fields[:len(fields):len(fields)], extra...)
	}
	values := map[string]string{}
	keys := map[string]string{}
	for _, f := range fields {
		v := c.Values[f.Key]
		if f.Key != "password" {
			v = strings.TrimSpace(v)
		}
		if !f.Optional && v == "" {
			return nil, nil, fmt.Errorf("请填写%s", f.Label)
		}
		if f.Kind == "url" || f.Key == "url" {
			u, err := url.Parse(v)
			if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Fragment != "" || (f.Key == "server" && u.RawQuery != "") {
				return nil, nil, errors.New("请填写有效的 http 或 https 地址")
			}
		}
		if f.Kind == "password" {
			if v != "" {
				keys[f.Key] = v
			}
		} else {
			values[f.Key] = v
		}
	}
	if c.Type == "webhook" && values["preset"] == "custom" && !json.Valid([]byte(values["body"])) {
		return nil, nil, errors.New("JSON 格式有误，请将模板变量放在双引号内")
	}
	if c.Type == "email" {
		port, err := strconv.ParseUint(values["port"], 10, 16)
		_, fromErr := mail.ParseAddress(values["from"])
		_, toErr := mail.ParseAddressList(values["to"])
		if err != nil || port == 0 || fromErr != nil || toErr != nil {
			return nil, nil, errors.New("请检查端口和收发件人地址")
		}
		if (values["user"] == "") != (keys["password"] == "") {
			return nil, nil, errors.New("用户名和密码需同时填写或同时留空")
		}
	}
	return values, keys, nil
}

// Deliver expects credentials to have been merged into Values.
func (c Config) Deliver(m Message) error {
	v := c.Values
	switch c.Type {
	case "bark":
		return (&bark{v["server"], v["key"]}).send(m)
	case "serverchan":
		return (&serverChan{v["key"]}).send(m)
	case "dingtalk":
		return (&dingTalk{v["key"], v["secret"]}).send(m)
	case "telegram":
		return (&telegram{v["key"], v["chat"], v["topic"]}).send(m)
	case "discord":
		return (&discord{v["key"], v["user"]}).send(m)
	case "gotify":
		return (&gotify{v["server"], v["key"]}).send(m)
	case "qmsg":
		return (&qmsg{v["server"], v["key"], v["user"], v["bot"]}).send(m)
	case "email":
		return (&smtpConfig{
			Server: v["server"], Port: v["port"],
			From: v["from"], To: v["to"],
			UseSSL: v["tls"] == "implicit", RequiresAuth: v["user"] != "",
			smtpCredentials: smtpCredentials{v["user"], v["password"]},
		}).send(m)
	case "webhook":
		return (&webhook{
			Preset: v["preset"], URL: v["url"],
			Headers: v["headers"], Body: v["body"],
			Token: v["key"], Target: v["target"],
		}).send(m)
	}
	return ErrConfig
}

func (c Config) UsesIcon() bool {
	switch c.Type {
	case "bark":
		return true
	case "webhook":
		switch c.Values["preset"] {
		case "ntfy", "discord":
			return true
		case "custom":
			return strings.Contains(c.Values["body"], "{icon}")
		}
	}
	return false
}
