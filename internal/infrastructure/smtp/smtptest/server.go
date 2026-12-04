// Package smtptest runs a fake SMTP server for tests.
package smtptest

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
)

// Received is one message the server accepted.
type Received struct {
	User string   // who signed in (AUTH), "" for no one
	From string   // MAIL FROM line
	To   []string // RCPT TO lines
	// Data is the message as sent, dot-stuffing removed.
	Data string
}

// Server speaks just enough SMTP in clear text, without sign-in.
type Server struct {
	Port int
	// Messages receives each accepted message.
	Messages chan Received
	// Roots trusts the server's certificate, for STARTTLS (NewTLSServer).
	Roots *x509.CertPool
	tls   *tls.Config
	// Password is the one AUTH accepts, for any user.
	Password string
}

// NewTLSServer is NewServer offering STARTTLS, with a certificate for 127.0.0.1 that Roots trusts, then AUTH PLAIN
// and LOGIN with password.
func NewTLSServer(t testing.TB, password string) *Server {
	t.Helper()
	h := httptest.NewUnstartedServer(nil) // only for its test certificate
	h.StartTLS()
	cfg, roots := h.TLS.Clone(), x509.NewCertPool()
	roots.AddCert(h.Certificate())
	h.Close()
	cfg.NextProtos = nil
	s := NewServer(t, "STARTTLS", "AUTH PLAIN LOGIN")
	s.tls, s.Roots, s.Password = cfg, roots, password
	return s
}

// NewServer listens on 127.0.0.1 until the test ends. Extensions are
// advertised in the EHLO reply (STARTTLS…).
func NewServer(t testing.TB, extensions ...string) *Server {
	t.Helper()
	l, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	s := &Server{Port: l.Addr().(*net.TCPAddr).Port, Messages: make(chan Received, 16)}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(conn, extensions)
		}
	}()
	return s
}

func (s *Server) serve(conn net.Conn, extensions []string) {
	defer func() { _ = conn.Close() }()
	r := bufio.NewReader(conn)
	say := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
	read := func() string {
		line, _ := r.ReadString('\n')
		return strings.TrimRight(line, "\r\n")
	}
	say("220 mailtest")
	var m Received
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		switch cmd, _, _ := strings.Cut(line, " "); strings.ToUpper(cmd) {
		case "EHLO", "HELO":
			say("250-mailtest")
			for _, e := range extensions {
				say("250-" + e)
			}
			say("250 8BITMIME")
		case "MAIL":
			m = Received{User: m.User, From: line}
			say("250 ok")
		case "RCPT":
			m.To = append(m.To, line)
			say("250 ok")
		case "DATA":
			say("354 go on")
			var data strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				data.WriteString(strings.TrimPrefix(l, "."))
			}
			m.Data = data.String()
			s.Messages <- m
			say("250 queued")
		case "STARTTLS":
			say("220 go ahead")
			tc := tls.Server(conn, s.tls)
			if tc.HandshakeContext(context.Background()) != nil {
				return
			}
			conn, r = tc, bufio.NewReader(tc)
		case "AUTH":
			var user, password string
			switch _, rest, _ := strings.Cut(line, " "); {
			case strings.HasPrefix(strings.ToUpper(rest), "PLAIN "):
				raw, _ := base64.StdEncoding.DecodeString(rest[len("PLAIN "):])
				if parts := strings.Split(string(raw), "\x00"); len(parts) == 3 {
					user, password = parts[1], parts[2]
				}
			case strings.EqualFold(rest, "LOGIN"):
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Username:")))
				u, _ := base64.StdEncoding.DecodeString(read())
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Password:")))
				p, _ := base64.StdEncoding.DecodeString(read())
				user, password = string(u), string(p)
			}
			if password != s.Password || s.Password == "" {
				say("535 wrong credentials")
				continue
			}
			m.User = user
			say("235 signed in")
		case "RSET", "NOOP":
			say("250 ok")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("502 not implemented")
		}
	}
}
