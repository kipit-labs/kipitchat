// Package config reads kipitchat's settings from KIPITCHAT_* environment variables.
package config

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
)

type Config struct {
	// Addr is the HTTP listen address for the app and API.
	Addr string
	// DataDir holds the SQLite database and the messages' pictures and files. Must be on a local disk (never NFS/SMB).
	DataDir string
	// LogLevel is one of debug, info, warn, error.
	LogLevel string
	// SetupToken, if set, replaces the random token printed on first start
	// that is required to create the admin account.
	SetupToken string
	// RegistrationEnabled lets anyone create an account once the admin
	// exists. Off, only the admin's invites let people in.
	RegistrationEnabled bool
	// AppURL is the public URL, used in invite links.
	AppURL string
	// CookieSecure marks the session cookie Secure (__Host-) and turns on HSTS: on by default with an https AppURL.
	CookieSecure bool
	// RealIPHeader is the header a reverse proxy puts the client IP in, e.g.
	// CF-Connecting-IP; read only on requests from TrustedProxies.
	RealIPHeader   string
	TrustedProxies []netip.Prefix
	// SMTP* is the server email goes through (invites, password resets). With no host, the app sends no email.
	SMTPHost, SMTPSecurity, SMTPUsername, SMTPPassword, SMTPFrom string
	SMTPPort                                                     int
	// OIDC* is the OpenID Connect provider (kipitid) people sign in at; with no issuer, they sign in with passwords.
	OIDCIssuer, OIDCClientID, OIDCClientSecret string
	// LocalLoginOff (KIPITCHAT_LOCAL_LOGIN=false) stops passwords and passkeys signing in: the provider is the only way in.
	LocalLoginOff bool
	// SecretKey (KIPITCHAT_SECRET_KEY) seals the authenticator apps' keys in the database; without it, no one can turn
	// an authenticator app on (passkeys still serve as a second factor).
	SecretKey string
	// AdminMFA (KIPITCHAT_ADMIN_MFA) has the admin pages ask for a second factor. Only "false" turns it off: a typo keeps it on.
	AdminMFA bool
	// AuditRetention is how long the audit log is kept (KIPITCHAT_AUDIT_RETENTION_DAYS); accounts.KeepAudit for ever.
	AuditRetention time.Duration
	// VoicePort is the UDP and TCP port all voice goes through (7881); 0 takes any free ones.
	VoicePort int
	// PublicIP is the IPv4 address clients reach the voice port at, announced in place of the host's own addresses
	// (a container's are private).
	PublicIP string
	// MaxScreens is how many screens may be shared at once on the server (KIPITCHAT_MAX_SCREENS, 4), 0 for none, and
	// ScreenKbps the most each sends, to the server and to each who watches it (KIPITCHAT_SCREEN_KBPS, 2500).
	MaxScreens, ScreenKbps int

	// GIFAPIKey (KIPITCHAT_GIF_API_KEY) is the KLIPY app key the GIF picker searches with; without it, GIFs are off.
	// GIFAPIURL (KIPITCHAT_GIF_API_URL) replaces KLIPY's API, for tests: its media then come only from its own host.
	GIFAPIKey, GIFAPIURL string

	// MaxFile is how large a file other than a picture may be, in bytes (KIPITCHAT_MAX_FILE_MB, 25); 0 takes none.
	MaxFile int64

	// LinkPreviews (KIPITCHAT_LINK_PREVIEWS) has the server read the pages people link to, off by default.
	// LinkPreviewTestAddr (KIPITCHAT_LINK_PREVIEW_TEST_ADDR) is an address it may reach though it isn't public, for tests.
	LinkPreviews        bool
	LinkPreviewTestAddr netip.AddrPort

	// S3 is the bucket the messages' pictures and files go to; nil keeps them in PicturesPath.
	S3 *S3

	// Version is the running build (set by main, not the environment).
	Version string
}

// S3 is an S3-compatible bucket (KIPITCHAT_S3_*).
type S3 struct{ Endpoint, Bucket, AccessKeyID, SecretAccessKey, Region string }

func Load() (Config, error) {
	addr := env("KIPITCHAT_ADDR", ":8080")
	_, port, _ := net.SplitHostPort(addr)
	appURL := strings.TrimRight(env("KIPITCHAT_APP_URL", "http://localhost:"+port), "/")
	c := Config{
		Addr:                addr,
		DataDir:             env("KIPITCHAT_DATA_DIR", "/data"),
		LogLevel:            env("KIPITCHAT_LOG_LEVEL", "info"),
		SetupToken:          env("KIPITCHAT_SETUP_TOKEN", ""),
		RegistrationEnabled: env("KIPITCHAT_REGISTRATION_ENABLED", "false") == "true",
		AppURL:              appURL,
		CookieSecure:        env("KIPITCHAT_COOKIE_SECURE", strconv.FormatBool(strings.HasPrefix(appURL, "https://"))) == "true",
		RealIPHeader:        strings.TrimSpace(env("KIPITCHAT_REAL_IP_HEADER", "")),
		TrustedProxies:      prefixes(env("KIPITCHAT_TRUSTED_PROXIES", "")),

		SMTPHost:     env("KIPITCHAT_SMTP_HOST", ""),
		SMTPSecurity: env("KIPITCHAT_SMTP_SECURITY", "starttls"),
		SMTPUsername: env("KIPITCHAT_SMTP_USERNAME", ""),
		SMTPPassword: env("KIPITCHAT_SMTP_PASSWORD", ""),
		SMTPFrom:     env("KIPITCHAT_SMTP_FROM", ""),

		OIDCIssuer:       strings.TrimRight(env("KIPITCHAT_OIDC_ISSUER", ""), "/"),
		OIDCClientID:     env("KIPITCHAT_OIDC_CLIENT_ID", ""),
		OIDCClientSecret: env("KIPITCHAT_OIDC_CLIENT_SECRET", ""),
		LocalLoginOff:    env("KIPITCHAT_LOCAL_LOGIN", "true") == "false",
		SecretKey:        env("KIPITCHAT_SECRET_KEY", ""),
		AdminMFA:         env("KIPITCHAT_ADMIN_MFA", "true") != "false",
		PublicIP:         strings.TrimSpace(env("KIPITCHAT_PUBLIC_IP", "")),
		GIFAPIKey:        strings.TrimSpace(env("KIPITCHAT_GIF_API_KEY", "")),
		LinkPreviews:     env("KIPITCHAT_LINK_PREVIEWS", "false") == "true",
		GIFAPIURL:        strings.TrimSpace(env("KIPITCHAT_GIF_API_URL", "")),
	}
	if endpoint := strings.TrimRight(env("KIPITCHAT_S3_ENDPOINT", ""), "/"); endpoint != "" {
		c.S3 = &S3{Endpoint: endpoint, Bucket: env("KIPITCHAT_S3_BUCKET", "kipitchat"), AccessKeyID: env("KIPITCHAT_S3_ACCESS_KEY_ID", ""),
			SecretAccessKey: env("KIPITCHAT_S3_SECRET_ACCESS_KEY", ""), Region: env("KIPITCHAT_S3_REGION", "us-east-1")}
		if c.S3.AccessKeyID == "" || c.S3.SecretAccessKey == "" {
			return c, errors.New("KIPITCHAT_S3_ENDPOINT needs KIPITCHAT_S3_ACCESS_KEY_ID and KIPITCHAT_S3_SECRET_ACCESS_KEY")
		}
	}
	var err error
	if c.SMTPPort, err = strconv.Atoi(env("KIPITCHAT_SMTP_PORT", "587")); err != nil {
		return c, errors.New("KIPITCHAT_SMTP_PORT must be a number")
	}
	if c.VoicePort, err = strconv.Atoi(env("KIPITCHAT_VOICE_PORT", "7881")); err != nil || c.VoicePort < 0 || c.VoicePort > 65535 {
		return c, errors.New("KIPITCHAT_VOICE_PORT must be a port number")
	}
	if c.MaxScreens, err = strconv.Atoi(env("KIPITCHAT_MAX_SCREENS", "4")); err != nil || c.MaxScreens < 0 || c.MaxScreens > 100 {
		return c, errors.New("KIPITCHAT_MAX_SCREENS must be a number of screens, up to 100, or 0 to have none shared")
	}
	if c.ScreenKbps, err = strconv.Atoi(env("KIPITCHAT_SCREEN_KBPS", "2500")); err != nil || c.ScreenKbps < 200 || c.ScreenKbps > 20_000 {
		return c, errors.New("KIPITCHAT_SCREEN_KBPS must be a number of kilobits a second, from 200 to 20000")
	}
	mb, err := strconv.ParseInt(env("KIPITCHAT_MAX_FILE_MB", "25"), 10, 64)
	if err != nil || mb < 0 || mb > 1024 {
		return c, errors.New("KIPITCHAT_MAX_FILE_MB must be a number of megabytes, up to 1024, or 0 to take no files but pictures")
	}
	c.MaxFile = mb << 20
	if test := env("KIPITCHAT_LINK_PREVIEW_TEST_ADDR", ""); test != "" {
		if c.LinkPreviewTestAddr, err = netip.ParseAddrPort(test); err != nil {
			return c, errors.New("KIPITCHAT_LINK_PREVIEW_TEST_ADDR must be an IP address and a port")
		}
	}
	days, err := strconv.Atoi(env("KIPITCHAT_AUDIT_RETENTION_DAYS", "365"))
	if err != nil || days < 0 || days > 36500 { // a duration holds 292 years: past that it would turn negative
		return c, errors.New("KIPITCHAT_AUDIT_RETENTION_DAYS must be a number of days, up to 36500, or 0 to keep the audit log for ever")
	}
	if c.AuditRetention = time.Duration(days) * 24 * time.Hour; days == 0 {
		c.AuditRetention = accounts.KeepAudit
	}
	if ip, err := netip.ParseAddr(c.PublicIP); c.PublicIP != "" && (err != nil || !ip.Is4()) {
		return c, errors.New("KIPITCHAT_PUBLIC_IP must be an IPv4 address")
	}
	if c.RealIPHeader != "" && len(c.TrustedProxies) == 0 {
		return c, errors.New("KIPITCHAT_REAL_IP_HEADER needs KIPITCHAT_TRUSTED_PROXIES: the proxies allowed to set it")
	}
	if (c.OIDCIssuer == "") != (c.OIDCClientID == "") || (c.OIDCIssuer == "") != (c.OIDCClientSecret == "") {
		return c, errors.New("KIPITCHAT_OIDC_ISSUER, KIPITCHAT_OIDC_CLIENT_ID and KIPITCHAT_OIDC_CLIENT_SECRET go together")
	}
	if c.LocalLoginOff && c.OIDCIssuer == "" {
		return c, errors.New("KIPITCHAT_LOCAL_LOGIN=false needs KIPITCHAT_OIDC_ISSUER: no one could sign in")
	}
	return c, nil
}

func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "kipitchat.db")
}

// PicturesPath is the directory of the messages' pictures and files; with S3, of those kept before it.
func (c Config) PicturesPath() string {
	return filepath.Join(c.DataDir, "pictures")
}

// prefixes parses a comma-separated list of CIDRs or addresses, skipping
// invalid entries.
func prefixes(list string) []netip.Prefix {
	var out []netip.Prefix
	for _, f := range strings.Split(list, ",") {
		f = strings.TrimSpace(f)
		if p, err := netip.ParsePrefix(f); err == nil {
			out = append(out, p.Masked())
		} else if a, err := netip.ParseAddr(f); err == nil {
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		}
	}
	return out
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
