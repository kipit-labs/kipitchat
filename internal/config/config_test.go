package config

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
)

func TestPrefixes(t *testing.T) {
	got := prefixes("10.42.0.0/16, 127.0.0.1,junk, ::1")
	want := []netip.Prefix{
		netip.MustParsePrefix("10.42.0.0/16"),
		netip.MustParsePrefix("127.0.0.1/32"),
		netip.MustParsePrefix("::1/128"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("prefixes = %v, want %v", got, want)
	}
}

func TestLoad(t *testing.T) {
	t.Setenv("KIPITCHAT_ADDR", ":9090")
	c, err := Load()
	if err != nil || c.AppURL != "http://localhost:9090" {
		t.Errorf("AppURL = %q (%v), want the listen port on localhost", c.AppURL, err)
	}
	t.Setenv("KIPITCHAT_REAL_IP_HEADER", "CF-Connecting-IP")
	if _, err := Load(); err == nil {
		t.Error("a real IP header without trusted proxies was accepted")
	}
}

// Secure cookies follow the app URL's scheme unless set.
func TestCookieSecure(t *testing.T) {
	for _, tc := range []struct {
		appURL, set string
		want        bool
	}{
		{"", "", false},
		{"http://chat.example.com", "", false},
		{"https://chat.example.com", "", true},
		{"https://chat.example.com", "false", false},
		{"http://chat.example.com", "true", true},
	} {
		t.Setenv("KIPITCHAT_APP_URL", tc.appURL)
		t.Setenv("KIPITCHAT_COOKIE_SECURE", tc.set)
		if c, err := Load(); err != nil || c.CookieSecure != tc.want {
			t.Errorf("%q with %q: %v, %v", tc.appURL, tc.set, c.CookieSecure, err)
		}
	}
}

func TestSMTPPort(t *testing.T) {
	if c, err := Load(); err != nil || c.SMTPPort != 587 || c.SMTPSecurity != "starttls" {
		t.Errorf("defaults: %d %q %v", c.SMTPPort, c.SMTPSecurity, err)
	}
	t.Setenv("KIPITCHAT_SMTP_PORT", "four")
	if _, err := Load(); err == nil {
		t.Error("a port that isn't a number")
	}
}

// The provider's three settings go together, and only a provider lets local sign-in go.
func TestOIDC(t *testing.T) {
	if c, err := Load(); err != nil || c.OIDCIssuer != "" || c.LocalLoginOff {
		t.Errorf("defaults: %+v %v", c, err)
	}
	t.Setenv("KIPITCHAT_LOCAL_LOGIN", "false")
	if _, err := Load(); err == nil {
		t.Error("local login off with no provider")
	}
	t.Setenv("KIPITCHAT_OIDC_ISSUER", "https://id.example.com/")
	if _, err := Load(); err == nil {
		t.Error("an issuer with no client")
	}
	t.Setenv("KIPITCHAT_OIDC_CLIENT_ID", "kipitchat")
	t.Setenv("KIPITCHAT_OIDC_CLIENT_SECRET", "secret")
	if c, err := Load(); err != nil || c.OIDCIssuer != "https://id.example.com" || !c.LocalLoginOff {
		t.Errorf("connected: %+v %v", c, err)
	}
}

func TestVoice(t *testing.T) {
	if c, err := Load(); err != nil || c.VoicePort != 7881 || c.PublicIP != "" {
		t.Errorf("defaults: %d %q %v", c.VoicePort, c.PublicIP, err)
	}
	for _, bad := range []struct{ port, ip string }{{"udp", ""}, {"70000", ""}, {"-1", ""}, {"7881", "nowhere"}, {"7881", "2001:db8::1"}} {
		t.Setenv("KIPITCHAT_VOICE_PORT", bad.port)
		t.Setenv("KIPITCHAT_PUBLIC_IP", bad.ip)
		if _, err := Load(); err == nil {
			t.Errorf("port %q, IP %q accepted", bad.port, bad.ip)
		}
	}
	t.Setenv("KIPITCHAT_VOICE_PORT", "0")
	t.Setenv("KIPITCHAT_PUBLIC_IP", " 203.0.113.7 ")
	if c, err := Load(); err != nil || c.VoicePort != 0 || c.PublicIP != "203.0.113.7" {
		t.Errorf("set: %d %q %v", c.VoicePort, c.PublicIP, err)
	}
}

func TestScreens(t *testing.T) {
	if c, err := Load(); err != nil || c.MaxScreens != 4 || c.ScreenKbps != 2500 {
		t.Errorf("defaults: %d %d %v", c.MaxScreens, c.ScreenKbps, err)
	}
	for _, bad := range []struct{ screens, kbps string }{{"-1", ""}, {"101", ""}, {"all", ""}, {"", "199"}, {"", "20001"}, {"", "fast"}} {
		t.Setenv("KIPITCHAT_MAX_SCREENS", bad.screens)
		t.Setenv("KIPITCHAT_SCREEN_KBPS", bad.kbps)
		if _, err := Load(); err == nil {
			t.Errorf("%q screens at %q accepted", bad.screens, bad.kbps)
		}
	}
	t.Setenv("KIPITCHAT_MAX_SCREENS", "0")
	t.Setenv("KIPITCHAT_SCREEN_KBPS", "1000")
	if c, err := Load(); err != nil || c.MaxScreens != 0 || c.ScreenKbps != 1000 {
		t.Errorf("set: %d %d %v", c.MaxScreens, c.ScreenKbps, err)
	}
}

// Admins need a second factor unless told "false": a typo keeps it on.
func TestAdminMFA(t *testing.T) {
	for set, want := range map[string]bool{"": true, "true": true, "off": true, "False": true, "false": false} {
		t.Setenv("KIPITCHAT_ADMIN_MFA", set)
		if c, err := Load(); err != nil || c.AdminMFA != want {
			t.Errorf("%q: %v, %v", set, c.AdminMFA, err)
		}
	}
}

// The audit log is kept a year unless told otherwise, for ever at 0; what can't be read stops the start, deleting nothing.
func TestAuditRetention(t *testing.T) {
	for set, want := range map[string]time.Duration{"": accounts.DefaultAuditRetention, "30": 30 * 24 * time.Hour, "0": accounts.KeepAudit} {
		t.Setenv("KIPITCHAT_AUDIT_RETENTION_DAYS", set)
		if c, err := Load(); err != nil || c.AuditRetention != want {
			t.Errorf("%q: %v, %v", set, c.AuditRetention, err)
		}
	}
	for _, bad := range []string{"-1", "1y", "1.5", "36501"} {
		t.Setenv("KIPITCHAT_AUDIT_RETENTION_DAYS", bad)
		if _, err := Load(); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// Files are 25 MB at most unless told otherwise; 0 turns them off, and what can't be read stops the start.
func TestMaxFile(t *testing.T) {
	for set, want := range map[string]int64{"": 25 << 20, "100": 100 << 20, "0": 0} {
		t.Setenv("KIPITCHAT_MAX_FILE_MB", set)
		if c, err := Load(); err != nil || c.MaxFile != want {
			t.Errorf("%q: %d, %v", set, c.MaxFile, err)
		}
	}
	for _, bad := range []string{"-1", "25MB", "1025"} {
		t.Setenv("KIPITCHAT_MAX_FILE_MB", bad)
		if _, err := Load(); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// The server reads the pages people link to only when told "true".
func TestLinkPreviews(t *testing.T) {
	for set, want := range map[string]bool{"": false, "yes": false, "true": true} {
		t.Setenv("KIPITCHAT_LINK_PREVIEWS", set)
		if c, err := Load(); err != nil || c.LinkPreviews != want || c.LinkPreviewTestAddr.IsValid() {
			t.Errorf("%q: %v, %v", set, c.LinkPreviews, err)
		}
	}
	t.Setenv("KIPITCHAT_LINK_PREVIEW_TEST_ADDR", "127.0.0.1:2797")
	if c, err := Load(); err != nil || c.LinkPreviewTestAddr.String() != "127.0.0.1:2797" {
		t.Errorf("test address: %v, %v", c.LinkPreviewTestAddr, err)
	}
	t.Setenv("KIPITCHAT_LINK_PREVIEW_TEST_ADDR", "localhost")
	if _, err := Load(); err == nil {
		t.Error("a name was accepted")
	}
}

func TestLoadS3(t *testing.T) {
	if c, err := Load(); err != nil || c.S3 != nil {
		t.Errorf("no endpoint: %+v, %v", c.S3, err)
	}
	t.Setenv("KIPITCHAT_S3_ENDPOINT", "http://garage:3900/")
	if _, err := Load(); err == nil {
		t.Error("a bucket without keys was accepted")
	}
	t.Setenv("KIPITCHAT_S3_ACCESS_KEY_ID", "id")
	t.Setenv("KIPITCHAT_S3_SECRET_ACCESS_KEY", "secret")
	c, err := Load()
	if err != nil || c.S3 == nil || *c.S3 != (S3{Endpoint: "http://garage:3900", Bucket: "kipitchat", AccessKeyID: "id", SecretAccessKey: "secret", Region: "us-east-1"}) {
		t.Errorf("s3 = %+v, %v", c.S3, err)
	}
}
