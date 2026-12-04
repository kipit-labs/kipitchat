// Package smtp sends email through the SMTP server the hoster sets (their provider's relay: SES, Postmark, Gmail…).
// kipitchat never runs a mail server itself: deliverability needs a reputation it doesn't have.
package smtp

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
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

// How the connection to the server is encrypted.
const (
	StartTLS = "starttls" // upgrade a plain connection (port 587); refused when the server doesn't offer it
	TLS      = "tls"      // TLS from the start (port 465)
	None     = "none"     // clear text: only for a relay on the same host or network, and never with a password
)

// Config is the server email goes through.
type Config struct {
	Host     string
	Port     int
	Security string
	Username string
	Password string
	// From is the sender, an address with an optional name ("kipitchat <chat@example.com>").
	From string
}

// Mailer implements accounts.Mailer.
type Mailer struct {
	cfg   Config
	from  *mail.Address
	roots *x509.CertPool // nil: the system's; tests trust their server's certificate
}

// New checks cfg is complete and consistent; it doesn't connect.
func New(cfg Config) (*Mailer, error) {
	if cfg.Host == "" || strings.ContainsAny(cfg.Host, " /:") {
		return nil, errors.New("smtp: the host must be a host name or IP address")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return nil, errors.New("smtp: the port must be between 1 and 65535")
	}
	if !slices.Contains([]string{StartTLS, TLS, None}, cfg.Security) {
		return nil, errors.New("smtp: security must be starttls, tls or none")
	}
	if cfg.Security == None && cfg.Username != "" {
		return nil, errors.New("smtp: signing in needs tls or starttls, or the password would travel in clear text")
	}
	from, err := mail.ParseAddress(strings.TrimSpace(cfg.From))
	if err != nil {
		return nil, fmt.Errorf("smtp: the sender %q is not an email address", cfg.From)
	}
	return &Mailer{cfg: cfg, from: from}, nil
}

// Send delivers a plain-text email; ctx bounds the whole exchange.
func (s *Mailer) Send(ctx context.Context, recipient, subject, text string) error {
	to, err := mail.ParseAddress(recipient)
	if err != nil {
		return fmt.Errorf("smtp: the recipient %q is not an email address", recipient)
	}
	body, err := build(s.from, to, subject, text, time.Now())
	if err != nil {
		return err
	}
	c, err := s.dial(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.Mail(s.from.Address); err != nil {
		return fmt.Errorf("smtp: sender refused: %w", err)
	}
	if err := c.Rcpt(to.Address); err != nil {
		return fmt.Errorf("smtp: recipient %s refused: %w", to.Address, err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	if _, err := w.Write(body); err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp: message refused: %w", err)
	}
	return c.Quit()
}

// dial connects, upgrades to TLS as configured and signs in. The connection is closed when ctx ends.
func (s *Mailer) dial(ctx context.Context) (*smtp.Client, error) {
	cfg := s.cfg
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	tc := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12, RootCAs: s.roots}
	var conn net.Conn
	var err error
	if cfg.Security == TLS {
		conn, err = (&tls.Dialer{Config: tc}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return nil, fmt.Errorf("smtp: cannot connect to %s: %w", addr, err)
	}
	if d, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(d)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	c, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		stop()
		_ = conn.Close()
		return nil, fmt.Errorf("smtp: %s: %w", addr, err)
	}
	if err := setup(c, cfg, tc); err != nil {
		stop()
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

func setup(c *smtp.Client, cfg Config, tc *tls.Config) error {
	if err := c.Hello("localhost"); err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	if cfg.Security == StartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fmt.Errorf("smtp: %s doesn't offer STARTTLS; use tls or another port", cfg.Host)
		}
		if err := c.StartTLS(tc); err != nil {
			return fmt.Errorf("smtp: STARTTLS: %w", err)
		}
	}
	if cfg.Username == "" {
		return nil
	}
	ok, mechs := c.Extension("AUTH")
	if !ok {
		return fmt.Errorf("smtp: %s doesn't accept a sign-in; clear the username", cfg.Host)
	}
	var auth smtp.Auth
	switch fields := strings.Fields(strings.ToUpper(mechs)); {
	case slices.Contains(fields, "PLAIN"):
		auth = smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
	case slices.Contains(fields, "LOGIN"):
		auth = loginAuth{cfg.Username, cfg.Password}
	default:
		return fmt.Errorf("smtp: %s offers no supported sign-in method (%s)", cfg.Host, mechs)
	}
	if err := c.Auth(auth); err != nil {
		return fmt.Errorf("smtp: sign-in refused: %w", err)
	}
	return nil
}

// loginAuth is the LOGIN mechanism, the only one some providers (Office 365) offer besides OAuth. Only used over TLS:
// New refuses a username without it.
type loginAuth struct{ username, password string }

func (a loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (a loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSuffix(string(fromServer), ":")) {
	case "username":
		return []byte(a.username), nil
	case "password":
		return []byte(a.password), nil
	}
	return nil, fmt.Errorf("unexpected LOGIN challenge %q", fromServer)
}

// build renders the email as a plain-text MIME message with CRLF line endings.
func build(from, to *mail.Address, subject, text string, now time.Time) ([]byte, error) {
	var b bytes.Buffer
	for _, h := range [][2]string{
		{"From", from.String()},
		{"To", to.String()},
		{"Subject", mime.QEncoding.Encode("utf-8", strings.Join(strings.Fields(subject), " "))},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", messageID(from.Address)},
		{"MIME-Version", "1.0"},
		{"Auto-Submitted", "auto-generated"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		b.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	b.WriteString("\r\n")
	qw := quotedprintable.NewWriter(&b)
	if _, err := io.WriteString(qw, strings.ReplaceAll(text, "\r\n", "\n")); err != nil {
		return nil, err
	}
	if err := qw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func messageID(from string) string {
	host := "kipitchat"
	if i := strings.LastIndexByte(from, '@'); i >= 0 {
		host = from[i+1:]
	}
	r := make([]byte, 12)
	_, _ = rand.Read(r)
	return "<" + hex.EncodeToString(r) + "@" + host + ">"
}
