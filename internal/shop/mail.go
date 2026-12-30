package shop

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

// Message is one email.
type Message struct {
	To, Subject, Body string
	FileName          string
	File              []byte // a PDF
}

// Mailer sends email.
type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// SMTP sends through a mail server, over TLS.
type SMTP struct {
	Host, Port, User, Password string
	From                       string // "Farm name <shop@example.com>"
}

func (s SMTP) Send(ctx context.Context, m Message) error {
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return fmt.Errorf("the from address: %w", err)
	}
	d := net.Dialer{Timeout: 15 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(s.Host, s.Port))
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(time.Minute))
	conf := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	if s.Port == "465" {
		conn = tls.Client(conn, conf)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok && s.Port != "465" {
		if err := c.StartTLS(conf); err != nil {
			return err
		}
	}
	if s.User != "" { // PlainAuth itself refuses to send a password over an open connection
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Password, s.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(m.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(m.bytes(from.String())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func (m Message) bytes(from string) []byte {
	var b bytes.Buffer
	one := strings.NewReplacer("\r", " ", "\n", " ")
	head := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, one.Replace(v)) }
	b64 := func(data []byte) {
		s := base64.StdEncoding.EncodeToString(data)
		for len(s) > 76 {
			b.WriteString(s[:76] + "\r\n")
			s = s[76:]
		}
		b.WriteString(s + "\r\n")
	}
	head("From", from)
	head("To", m.To)
	head("Subject", mime.QEncoding.Encode("utf-8", one.Replace(m.Subject)))
	head("Date", time.Now().Format(time.RFC1123Z))
	head("Message-ID", "<"+newToken()[:32]+"@farm-manager>")
	head("MIME-Version", "1.0")
	edge := newToken()[:32]
	head("Content-Type", `multipart/mixed; boundary="`+edge+`"`)
	b.WriteString("\r\n--" + edge + "\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	b64([]byte(m.Body))
	if len(m.File) > 0 {
		b.WriteString("--" + edge + "\r\nContent-Type: application/pdf\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: attachment; filename=\"" + one.Replace(m.FileName) + "\"\r\n\r\n")
		b64(m.File)
	}
	b.WriteString("--" + edge + "--\r\n")
	return b.Bytes()
}
