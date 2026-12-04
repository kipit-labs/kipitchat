package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	kipitidclient "github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitchat/internal/config"
	httpdelivery "github.com/kipit-labs/kipitchat/internal/delivery/http"
	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/kipitid"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/passkeys"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/security"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/smtp"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitchat/internal/usecase/channels"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/messages"
	"github.com/kipit-labs/kipitchat/internal/usecase/users"
	"github.com/kipit-labs/kipitchat/web"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

func main() {
	if err := serve(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.Version = version

	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		level = slog.LevelInfo
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	st, err := sqlite.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()

	app, err := wire(ctx, cfg, st, log)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("kipitchat listening", "addr", cfg.Addr, "version", version)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err = srv.Shutdown(shutdown)
	app.wait()
	return err
}

// wired is the app wire built.
type wired struct {
	handler http.Handler
	// wait returns once the emails on their way are sent.
	wait func()
	// sync pulls kipitid's changes now, nil when not connected to it.
	sync func(context.Context) error
}

// connect is kipitid's sync, when cfg's provider is kipitid: the puller the accounts module's links go through.
// Nothing when the provider isn't kipitid, or there is none; an error when it can't be told (waiting for the issuer
// first), or when kipitid's sync wrote the database, so the app doesn't run on a copy of kipitid's people that no
// longer follows it.
func connect(ctx context.Context, cfg config.Config, st *sqlite.Store, log *slog.Logger, ended func()) (*kipitidclient.Puller, error) {
	people := watched{st.People(cfg.OIDCIssuer), ended}
	// A database kipitid's sync wrote holds its people: their bans and deletions would no longer reach it.
	disconnected := func() (*kipitidclient.Puller, error) {
		if cur, err := people.Cursor(ctx); err != nil {
			return nil, err
		} else if cur != (kipitidclient.Cursor{}) {
			return nil, errors.New("this database holds kipitid's people: it runs connected to kipitid only")
		}
		return nil, nil
	}
	if cfg.OIDCIssuer == "" {
		return disconnected()
	}
	// The sync's own client: the API's signs people in. Each try is a new one: a client gives a failed discovery
	// again for a while instead of asking.
	var c *kipitidclient.Client
	ok, err := waitForIssuer(ctx, func(ctx context.Context) (bool, error) {
		c = kipitidclient.New(kipitidclient.Config{Issuer: cfg.OIDCIssuer, ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
			AppURL: cfg.AppURL, SecureCookies: cfg.CookieSecure}, nil)
		return c.IsKipitid(ctx)
	}, sleep, log)
	if err != nil {
		return nil, fmt.Errorf("can't tell whether the provider is kipitid: %w", err)
	}
	if !ok {
		return disconnected()
	}
	puller := c.Puller(people, kipitid.NoFriendships{})
	puller.Log = log
	log.Info("connected to kipitid: its bans, sign-outs and deletions reach kipitchat")
	return puller, nil
}

// watched is kipitid's people, calling ended after each change that may end sessions: a ban, a sign-out, a deletion.
type watched struct {
	kipitidclient.People
	ended func()
}

func (w watched) UpsertUser(ctx context.Context, u kipitidclient.User) error {
	err := w.People.UpsertUser(ctx, u)
	if err == nil && u.Banned {
		w.ended()
	}
	return err
}

func (w watched) RevokeSessions(ctx context.Context, subject, sid string, before time.Time) error {
	err := w.People.RevokeSessions(ctx, subject, sid, before)
	if err == nil {
		w.ended()
	}
	return err
}

func (w watched) DeleteUser(ctx context.Context, subject string) error {
	err := w.People.DeleteUser(ctx, subject)
	if err == nil {
		w.ended()
	}
	return err
}

// deviceKeySetting holds the key signing the known-device cookies, hex, made on first start: a restart doesn't forget
// the devices (and lock their owners out behind the per-email sign-in lock).
const deviceKeySetting = "device_key"

func deviceKey(ctx context.Context, st domain.SettingRepository) ([]byte, error) {
	v, err := st.Setting(ctx, deviceKeySetting)
	if err != nil {
		return nil, err
	}
	if v == "" {
		key := make([]byte, 32)
		_, _ = rand.Read(key) // crypto/rand never fails
		v = hex.EncodeToString(key)
		if err := st.SetSetting(ctx, deviceKeySetting, v); err != nil {
			return nil, err
		}
	}
	return hex.DecodeString(v)
}

// wire builds the app on an open store: the use cases, the API and the web app behind the real-IP and
// security-header middleware. Connected to kipitid, its sync runs until ctx ends.
func wire(ctx context.Context, cfg config.Config, st *sqlite.Store, log *slog.Logger) (wired, error) {
	opts := accounts.Options[domain.User]{Account: func(u *domain.User) *accounts.Account { return &u.Account },
		Hasher: security.NewBcryptHasher(0), Log: log, NewID: ids.New, Name: "kipitchat", KeyName: "KIPITCHAT_SECRET_KEY",
		SetupToken: cfg.SetupToken, SetupTokenName: "KIPITCHAT_SETUP_TOKEN", AppURL: cfg.AppURL, Registration: cfg.RegistrationEnabled,
		LocalOff: cfg.LocalLoginOff}
	if v, err := passkeys.New(cfg.AppURL); err != nil {
		log.Info("passkeys off", "err", err)
	} else {
		opts.Passkeys = v
	}
	if cfg.SMTPHost != "" { // else no email
		sm, err := smtp.New(smtp.Config{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Security: cfg.SMTPSecurity, Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword, From: cfg.SMTPFrom})
		if err != nil {
			return wired{}, err
		}
		opts.Mailer = sm
	}
	var err error
	if cfg.SecretKey == "" {
		log.Info("authenticator apps off: no KIPITCHAT_SECRET_KEY to seal their keys with; passkeys still serve as a second factor")
	} else if opts.Secrets, err = security.NewSecrets(cfg.SecretKey); err != nil {
		return wired{}, err
	}
	noSecondFactor(opts, log)
	if opts.DeviceKey, err = deviceKey(ctx, st); err != nil {
		return wired{}, err
	}
	// The sockets of people whose sessions kipitid ended close at once (the hub is made below, before any sync runs).
	var hub *ws.Hub
	puller, err := connect(ctx, cfg, st, log, func() { hub.Recheck(ctx) })
	if err != nil {
		return wired{}, err
	}
	if cfg.OIDCIssuer != "" {
		opts.Home = &accounts.Provider{Name: hostOf(cfg.OIDCIssuer), Issuer: cfg.OIDCIssuer}
		log.Info("OpenID Connect sign-in on", "issuer", cfg.OIDCIssuer, "local_login", !cfg.LocalLoginOff)
	}
	if puller != nil {
		opts.Kipitid = kipitid.Kipitid{Puller: puller, Links: st}
	}
	acc := accounts.New[domain.User](users.Repo{AccountRepository: st, Connected: puller != nil}, opts)
	if err := acc.InitAuth(ctx); err != nil {
		return wired{}, err
	}
	cs := communities.NewService(st)
	ms := messages.NewService(st, st, cs)
	hub = ws.New(ws.Options{
		Authenticate: func(ctx context.Context, token string) (string, error) {
			u, _, err := acc.Authenticate(ctx, token)
			return u.ID, err
		},
		Audience: cs.Audience,
		Typing: func(ctx context.Context, me, channelID string) (string, error) {
			c, err := ms.Typing(ctx, me, channelID)
			return c.CommunityID, err
		},
		Log: log})
	services := httpdelivery.Services{Accounts: acc, Users: users.NewService(st, puller != nil), PasskeysOff: opts.Passkeys == nil,
		Communities: cs, Channels: channels.NewService(st, cs), Messages: ms, Hub: hub}
	app := wired{wait: acc.Wait}
	if puller != nil {
		// A sync, then the links kipitid didn't take yet: they need kipitid's people here first.
		app.sync = func(ctx context.Context) error {
			if err := puller.Sync(ctx); err != nil {
				return err
			}
			return acc.FinishLinks(ctx)
		}
		services.Poke = puller.Poke
		services.Kipitid = true
		go func() {
			if err := app.sync(ctx); err != nil && ctx.Err() == nil {
				log.Warn("kipitid's first sync", "err", err)
			}
			puller.Run(ctx, func(err error) { log.Warn("kipitid sync", "err", err) })
		}()
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", httpdelivery.New(services, cfg, log))
	mux.Handle("/", web.Handler())
	app.handler = httpdelivery.RealIP(cfg.RealIPHeader, cfg.TrustedProxies)(httpdelivery.SecureHeaders(mux, cfg.CookieSecure))
	return app, nil
}

// noSecondFactor logs, as an error, a server where admins can't open the admin pages: they need a second factor, and
// none can be set up here. kipitchat starts all the same, as kipitid does: members aren't held back. With local login
// off, admins are the provider's, and its second factor counts.
func noSecondFactor(opts accounts.Options[domain.User], log *slog.Logger) {
	if opts.Secrets == nil && opts.Passkeys == nil && !opts.LocalOff {
		log.Error("admins can't open the admin pages: they need a second factor and none can be set up. Set KIPITCHAT_SECRET_KEY " +
			"(authenticator apps), or KIPITCHAT_APP_URL at a host name over HTTPS (passkeys)")
	}
}

// hostOf is the provider's host, as the sign-in pages name it.
func hostOf(issuer string) string {
	if u, err := url.Parse(issuer); err == nil && u.Host != "" {
		return u.Host
	}
	return issuer
}
