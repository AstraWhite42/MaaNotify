package channel

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func TestSMTPDelivery(t *testing.T) {
	for _, mode := range []string{"STARTTLS", "TLS"} {
		t.Run(mode, func(t *testing.T) { checkSMTPDelivery(t, mode == "TLS") })
	}
}

func checkSMTPDelivery(t *testing.T, implicit bool) {
	cert := httptest.NewTLSServer(nil)
	defer cert.Close()
	roots := x509.NewCertPool()
	roots.AddCert(cert.Certificate())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	cfg := smtpConfig{Server: host, Port: port, From: "sender@example.org", To: "me@example.org, you@example.org"}
	cfg.UseSSL = implicit
	from, _ := mail.ParseAddress(cfg.From)
	to, _ := mail.ParseAddressList(cfg.To)
	result := make(chan error, 1)
	go func() {
		result <- cfg.submit(from, to, Message{Title: "标题\r\nBcc: fake", Content: "<script>\n第二行"}, &tls.Config{ServerName: host, RootCAs: roots, MinVersion: tls.VersionTLS12})
	}()
	listener.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second))
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if !implicit {
		plain := textproto.NewConn(conn)
		plain.PrintfLine("220 test")
		if line, err := plain.ReadLine(); err != nil || !strings.HasPrefix(line, "EHLO ") {
			t.Fatal(line, err)
		}
		plain.PrintfLine("250-test")
		plain.PrintfLine("250 STARTTLS")
		if line, err := plain.ReadLine(); err != nil || line != "STARTTLS" {
			t.Fatal(line, err)
		}
		plain.PrintfLine("220 Ready")
	}
	smtp := textproto.NewConn(tls.Server(conn, cert.TLS))
	if implicit {
		smtp.PrintfLine("220 test")
	}
	for _, want := range []string{"EHLO ", "MAIL FROM:<sender@example.org>", "RCPT TO:<me@example.org>", "RCPT TO:<you@example.org>", "DATA"} {
		line, err := smtp.ReadLine()
		if err != nil || !strings.HasPrefix(line, want) {
			t.Fatalf("want %q, got %q (%v)", want, line, err)
		}
		if want == "DATA" {
			smtp.PrintfLine("354 go ahead")
		} else {
			smtp.PrintfLine("250 OK")
		}
	}
	data, err := smtp.ReadDotBytes()
	if err != nil {
		t.Fatal(err)
	}
	smtp.PrintfLine("250 queued")
	if line, err := smtp.ReadLine(); err != nil || line != "QUIT" {
		t.Fatal(line, err)
	}
	smtp.PrintfLine("221 bye")
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	email, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(email.Header.Get("Subject"))
	if err != nil || subject != "标题Bcc: fake" || email.Header.Get("Bcc") != "" {
		t.Fatal(subject, err)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(email.Body))
	if err != nil || !strings.Contains(string(body), "&lt;script&gt;<br>第二行") {
		t.Fatal(string(body), err)
	}
}

func TestSMTPValidation(t *testing.T) {
	cfg := smtpConfig{Server: "localhost", Port: "465", From: "me@example.org", To: "you@example.org", RequiresAuth: true}
	if err := cfg.send(Message{}); err != ErrConfig {
		t.Fatal("missing credentials")
	}
	cfg.RequiresAuth = false
	cfg.To += "\r\nBcc: third@example.org"
	if err := cfg.send(Message{}); err != ErrConfig {
		t.Fatal("accepted header injection")
	}
	cfg.To = "you@example.org"
	for _, port := range []string{"0", "65536", "-1", "not-a-number"} {
		cfg.Port = port
		if err := cfg.send(Message{}); err != ErrConfig {
			t.Fatalf("accepted port %q", port)
		}
	}
}

func TestSMTPRequiresSTARTTLS(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	cfg := smtpConfig{Server: host, Port: port, From: "sender@example.org", To: "me@example.org"}
	result := make(chan error, 1)
	go func() { result <- cfg.send(Message{}) }()
	listener.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second))
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	smtp := textproto.NewConn(conn)
	smtp.PrintfLine("220 test")
	if line, err := smtp.ReadLine(); err != nil || !strings.HasPrefix(line, "EHLO ") {
		t.Fatal(line, err)
	}
	smtp.PrintfLine("250 OK")
	if line, err := smtp.ReadLine(); err != io.EOF {
		t.Fatalf("expected disconnect before MAIL, got %q (%v)", line, err)
	}
	if err := <-result; err == nil {
		t.Fatal("accepted plaintext SMTP")
	}
}
