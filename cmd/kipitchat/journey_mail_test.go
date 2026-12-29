package main

import (
	"io"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts/smtp/smtptest"

	"github.com/kipit-labs/kipitchat/internal/config"
)

// text is the decoded body of a message the SMTP server received.
func text(t *testing.T, m smtptest.Received) (to, subject, body string) {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(m.Data))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(quotedprintable.NewReader(msg.Body))
	return msg.Header.Get("To"), msg.Header.Get("Subject"), string(raw)
}

// linkIn is the first URL in an email's text.
func linkIn(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, "http://kipitchat.test/")
	if i < 0 {
		t.Fatalf("no link in %q", body)
	}
	return strings.Fields(body[i:])[0]
}

// With an SMTP server: the admin's invite reaches Bo by email; Zoé signs up and verifies her email from the emailed
// link; Bo, having forgotten his password, resets it from the emailed link, which signs his other browser out.
func TestJourneyMail(t *testing.T) {
	t.Parallel()
	srv := smtptest.NewServer(t)
	app := newTestAppWith(t, func(c *config.Config) {
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", srv.Port, "none", "kipitchat <chat@kipitchat.test>"
		c.RegistrationEnabled = true
	})
	admin := app.setUp(t)
	var st struct{ EmailEnabled bool }
	want(t, "state", app.client(t).do("GET", "/api/auth/state", nil, &st), http.StatusOK)
	if !st.EmailEnabled {
		t.Error("mail off with an SMTP server")
	}

	var inv struct {
		Link      string
		EmailSent bool
	}
	want(t, "invite", admin.do("POST", "/api/admin/invites", map[string]any{"email": "bo@kipitchat.test", "send": true}, &inv), http.StatusCreated)
	to, subject, body := text(t, <-srv.Messages)
	if !inv.EmailSent || to != "<bo@kipitchat.test>" || subject != "You're invited to kipitchat" || linkIn(t, body) != inv.Link {
		t.Fatalf("invite %+v emailed to %q: %q %q", inv, to, subject, body)
	}
	_, token, _ := strings.Cut(inv.Link, "token=")
	bo := app.client(t)
	want(t, "accept", bo.do("POST", "/api/invites/accept", map[string]string{"token": token, "name": "Bo", "password": password}, nil), http.StatusCreated)

	// A sign-up waits for its email to be verified.
	zoe := app.client(t)
	want(t, "sign up", zoe.do("POST", "/api/auth/register", map[string]string{"email": "zoe@kipitchat.test", "name": "Zoé", "password": password, "language": "fr"},
		nil), http.StatusAccepted)
	app.wait()
	_, subject, body = text(t, <-srv.Messages)
	if subject != "Confirmez votre e-mail pour kipitchat" {
		t.Errorf("a sign-up in French, emailed %q", subject)
	}
	verify := linkIn(t, body)
	if !strings.HasPrefix(verify, "http://kipitchat.test/verify-email#token=") {
		t.Fatalf("sign-up email: %q", body)
	}
	_, token, _ = strings.Cut(verify, "token=")
	want(t, "not yet", zoe.do("POST", "/api/auth/login", map[string]string{"email": "zoe@kipitchat.test", "password": password}, nil), http.StatusUnauthorized)
	want(t, "verify", zoe.do("POST", "/api/auth/register/verify", map[string]string{"token": token}, nil), http.StatusCreated)
	want(t, "zoé signed in", zoe.do("GET", "/api/me", nil, nil), http.StatusOK)

	phone := app.client(t)
	want(t, "forgot", phone.do("POST", "/api/auth/password/forgot", map[string]string{"email": "bo@kipitchat.test"}, nil), http.StatusNoContent)
	app.wait()
	_, subject, body = text(t, <-srv.Messages)
	reset := linkIn(t, body)
	if subject != "Reset your password" || !strings.HasPrefix(reset, "http://kipitchat.test/reset-password#token=") {
		t.Fatalf("reset email: %q %q", subject, body)
	}
	_, token, _ = strings.Cut(reset, "token=")
	want(t, "new password", phone.do("POST", "/api/auth/password/reset", map[string]string{"token": token, "password": "a brand new password"}, nil), http.StatusOK)
	want(t, "signed in", phone.do("GET", "/api/me", nil, nil), http.StatusOK)
	want(t, "the other browser out", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	want(t, "link used", phone.do("POST", "/api/auth/password/reset", map[string]string{"token": token, "password": "yet another password"}, nil),
		http.StatusBadRequest, "invalid_reset")
}
