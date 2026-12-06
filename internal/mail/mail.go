// Package mail composes letters to representatives: mailto: links for the
// user's own mail app, or direct sending through their SMTP account.
package mail

import (
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	"policywatchai/internal/config"
)

// Message is an email to one or more recipients.
type Message struct {
	To      []string `json:"to"`
	Cc      []string `json:"cc"`
	Subject string   `json:"subject"`
	Body    string   `json:"body"`
}

// Clean trims recipients and drops empty ones.
func (m Message) Clean() Message {
	trim := func(xs []string) []string {
		var out []string
		for _, x := range xs {
			for _, part := range strings.FieldsFunc(x, func(r rune) bool { return r == ',' || r == ';' }) {
				if p := strings.TrimSpace(part); p != "" {
					out = append(out, p)
				}
			}
		}
		return out
	}
	m.To, m.Cc = trim(m.To), trim(m.Cc)
	m.Subject = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(m.Subject, "\r", " "), "\n", " "))
	return m
}

// Validate checks addresses.
func (m Message) Validate() error {
	if len(m.To) == 0 {
		return errors.New("add at least one recipient")
	}
	for _, a := range append(append([]string{}, m.To...), m.Cc...) {
		if _, err := mail.ParseAddress(a); err != nil {
			return fmt.Errorf("%q is not a valid email address", a)
		}
	}
	if strings.TrimSpace(m.Body) == "" {
		return errors.New("the message is empty")
	}
	return nil
}

// escape percent-encodes for mailto per RFC 6068 (spaces as %20, not +).
func escape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// MailtoURL builds an RFC 6068 mailto: URL.
func MailtoURL(m Message) string {
	m = m.Clean()
	var to []string
	for _, a := range m.To {
		to = append(to, strings.ReplaceAll(url.PathEscape(a), "%40", "@"))
	}
	var q []string
	if len(m.Cc) > 0 {
		q = append(q, "cc="+escape(strings.Join(m.Cc, ",")))
	}
	if m.Subject != "" {
		q = append(q, "subject="+escape(m.Subject))
	}
	if m.Body != "" {
		body := strings.ReplaceAll(strings.ReplaceAll(m.Body, "\r\n", "\n"), "\n", "\r\n")
		q = append(q, "body="+escape(body))
	}
	u := "mailto:" + strings.Join(to, ",")
	if len(q) > 0 {
		u += "?" + strings.Join(q, "&")
	}
	return u
}

// Configured reports whether SMTP sending is set up.
func Configured(c config.SMTP) bool {
	return c.Host != "" && c.Port > 0 && c.From != ""
}

// Send delivers the message through the user's SMTP server.
func Send(c config.SMTP, m Message) error {
	m = m.Clean()
	if err := m.Validate(); err != nil {
		return err
	}
	if !Configured(c) {
		return errors.New("set up an outgoing mail server in Settings first")
	}
	from, err := mail.ParseAddress(c.From)
	if err != nil {
		return fmt.Errorf("sender address: %w", err)
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	tlsCfg := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	dialer := &net.Dialer{Timeout: 20 * time.Second}
	if c.TLS || c.Port == 465 {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer cl.Close()
	if ok, _ := cl.Extension("STARTTLS"); ok && !(c.TLS || c.Port == 465) {
		if err := cl.StartTLS(tlsCfg); err != nil {
			return err
		}
	}
	if c.Username != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); err != nil {
			return fmt.Errorf("sign-in failed: %w", err)
		}
	}
	if err := cl.Mail(from.Address); err != nil {
		return err
	}
	for _, a := range append(append([]string{}, m.To...), m.Cc...) {
		pa, _ := mail.ParseAddress(a)
		if err := cl.Rcpt(pa.Address); err != nil {
			return fmt.Errorf("recipient %s refused: %w", a, err)
		}
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(compose(from, m)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

func compose(from *mail.Address, m Message) []byte {
	var b strings.Builder
	h := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	h("From", from.String())
	h("To", strings.Join(m.To, ", "))
	if len(m.Cc) > 0 {
		h("Cc", strings.Join(m.Cc, ", "))
	}
	h("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	h("Date", time.Now().Format(time.RFC1123Z))
	h("MIME-Version", "1.0")
	h("Content-Type", "text/plain; charset=utf-8")
	h("Content-Transfer-Encoding", "8bit")
	h("X-Mailer", "Policy Watch")
	b.WriteString("\r\n")
	body := strings.ReplaceAll(strings.ReplaceAll(m.Body, "\r\n", "\n"), "\n", "\r\n")
	// dot-stuffing is done by the smtp package's data writer
	b.WriteString(body)
	if !strings.HasSuffix(body, "\r\n") {
		b.WriteString("\r\n")
	}
	return []byte(b.String())
}
