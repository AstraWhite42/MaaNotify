package channel

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"html"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type smtpConfig struct {
	Server          string `json:"server"`
	Port            string `json:"port"`
	From            string `json:"from"`
	To              string `json:"to"`
	UseSSL          bool   `json:"-"`
	RequiresAuth    bool   `json:"-"`
	smtpCredentials `json:"-"`
}

type smtpCredentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (c *smtpConfig) send(m Message) error {
	port, err := strconv.ParseUint(c.Port, 10, 16)
	if err != nil || port == 0 || missing(c.Server) || (c.RequiresAuth && missing(c.Username, c.Password)) || strings.ContainsAny(c.From+c.To, "\r\n") {
		return ErrConfig
	}
	from, err := mail.ParseAddress(c.From)
	if err != nil {
		return ErrConfig
	}
	to, err := mail.ParseAddressList(c.To)
	if err != nil || len(to) == 0 {
		return ErrConfig
	}
	// SMTP replies may echo addresses, authentication data or message text.
	if err := c.submit(from, to, m, &tls.Config{ServerName: c.Server, MinVersion: tls.VersionTLS12}); err != nil {
		return errors.New("SMTP 连接、验证或投递失败")
	}
	return nil
}

func (c *smtpConfig) submit(from *mail.Address, to []*mail.Address, m Message, config *tls.Config) error {
	deadline := time.Now().Add(sendTimeout)
	dialer := net.Dialer{Deadline: deadline}
	conn, err := dialer.Dial("tcp", net.JoinHostPort(c.Server, c.Port))
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.SetDeadline(deadline); err != nil {
		return err
	}
	if c.UseSSL {
		conn = tls.Client(conn, config)
	}
	client, err := smtp.NewClient(conn, c.Server)
	if err != nil {
		return err
	}
	defer client.Close()
	if !c.UseSSL {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("SMTP server does not support STARTTLS")
		}
		if err = client.StartTLS(config); err != nil {
			return err
		}
	}
	if c.RequiresAuth {
		if _, ok := client.TLSConnectionState(); !ok {
			return errors.New("SMTP authentication requires TLS")
		}
		_, methods := client.Extension("AUTH")
		auth := smtp.PlainAuth("", c.Username, c.Password, c.Server)
		if fields := strings.Fields(methods); !slices.Contains(fields, "PLAIN") && slices.Contains(fields, "LOGIN") {
			auth = &loginAuth{config: c}
		}
		if err = client.Auth(auth); err != nil {
			return err
		}
	}
	if err = client.Mail(from.Address); err != nil {
		return err
	}
	recipients := make([]string, 0, len(to))
	for _, a := range to {
		if err = client.Rcpt(a.Address); err != nil {
			return err
		}
		recipients = append(recipients, a.String())
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err = writer.Write(m.email(from.String(), strings.Join(recipients, ", "))); err != nil {
		return err
	}
	if err = writer.Close(); err != nil {
		return err
	}
	// The final DATA response confirms acceptance, even if QUIT fails later.
	_ = client.Quit()
	return nil
}

func (m Message) email(from, to string) []byte {
	title := strings.NewReplacer("\r", "", "\n", "").Replace(m.Title)
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nDate: %s\r\nSubject: %s\r\n", from, to, time.Now().Format(time.RFC1123Z), mime.QEncoding.Encode("utf-8", title))
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	w := quotedprintable.NewWriter(&b)
	content := strings.ReplaceAll(html.EscapeString(strings.ReplaceAll(m.Content, "\r", "")), "\n", "<br>")
	fmt.Fprintf(w, "<!doctype html><html><body><h2>%s</h2><p>%s</p></body></html>", html.EscapeString(title), content)
	w.Close()
	return b.Bytes()
}

// Some SMTP servers offer LOGIN without PLAIN. Only respond to two challenges.
type loginAuth struct {
	config *smtpConfig
	step   int
}

func (a *loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	a.step++
	switch a.step {
	case 1:
		return []byte(a.config.Username), nil
	case 2:
		return []byte(a.config.Password), nil
	default:
		return nil, errors.New("unexpected SMTP authentication challenge")
	}
}
