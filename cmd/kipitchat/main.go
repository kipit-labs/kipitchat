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
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/passkeys"
	"github.com/kipit-labs/kipitid/accounts/security"
	"github.com/kipit-labs/kipitid/accounts/smtp"
	kipitidclient "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitchat/internal/config"
	httpdelivery "github.com/kipit-labs/kipitchat/internal/delivery/http"
	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/apps"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/kipitid"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/klipy"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/linkpreview"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/pictures"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/webpush"
	"github.com/kipit-labs/kipitchat/internal/usecase/channels"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/directs"
	"github.com/kipit-labs/kipitchat/internal/usecase/gifs"
	"github.com/kipit-labs/kipitchat/internal/usecase/messages"
	"github.com/kipit-labs/kipitchat/internal/usecase/push"
	"github.com/kipit-labs/kipitchat/internal/usecase/users"
	"github.com/kipit-labs/kipitchat/internal/usecase/voice"
	"github.com/kipit-labs/kipitchat/web"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

// serveDemo, in the browser's build, takes the place of serve (demo_js.go).
var serveDemo func() error

func main() {
	run := serve
	if serveDemo != nil {
		run = serveDemo
	}
	if len(os.Args) > 1 && os.Args[1] == "leave-kipitid" {
		run = func() error { return leaveCmd(os.Args[2:]) }
	}
	if err := run(); err != nil {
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

	app, err := wire(ctx, cfg, st, webpush.Sender{}, log)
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
	// wait returns once the emails and pushes on their way are sent.
	wait func()
	// sync pulls kipitid's changes now, nil when not connected to it.
	sync func(context.Context) error
	// sweep removes the pictures and files gone now, rather than within a minute.
	sweep func(context.Context) error
}

// connect is kipitid's sync, when cfg's provider is kipitid: the puller the accounts module's links go through.
// Nothing when the provider isn't kipitid, or there is none; an error when it can't be told (waiting for the issuer
// first), or when kipitid's sync wrote the database, so the app doesn't run on a copy of kipitid's people that no
// longer follows it.
func connect(ctx context.Context, cfg config.Config, st *sqlite.Store, log *slog.Logger, friendships social.Repo, ended func([]string), g gone) (*kipitidclient.Puller, error) {
	people := watch(st.People(cfg.OIDCIssuer), ended, g)
	// A database kipitid's sync wrote holds its people: their bans and deletions would no longer reach it.
	disconnected := func() (*kipitidclient.Puller, error) {
		if cur, err := people.Cursor(ctx); err != nil {
			return nil, err
		} else if cur != (kipitidclient.Cursor{}) {
			return nil, errors.New("this database holds kipitid's people: it runs connected to kipitid only, until it leaves it. " +
				"To leave and keep everyone, set the KIPITCHAT_OIDC_* settings back and run: kipitchat leave-kipitid <email of the admin to be>")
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
		c = newKipitid(cfg)
		return c.IsKipitid(ctx)
	}, sleep, log)
	if err != nil {
		return nil, fmt.Errorf("can't tell whether the provider is kipitid: %w", err)
	}
	if !ok {
		return disconnected()
	}
	if err := st.People(cfg.OIDCIssuer).FillAvatarIDs(ctx); err != nil {
		return nil, err
	}
	puller := c.Puller(people, friendships)
	puller.Log = log
	log.Info("connected to kipitid: its friendships, bans, sign-outs and deletions reach kipitchat")
	return puller, nil
}

// newKipitid is a client of kipitid's API; the HTTP API's own signs people in.
func newKipitid(cfg config.Config) *kipitidclient.Client {
	return kipitidclient.New(kipitidclient.Config{Issuer: cfg.OIDCIssuer, ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
		AppURL: cfg.AppURL, SecureCookies: cfg.CookieSecure}, nil)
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

// accountOptions are the accounts module's options any use of it here needs, the leave command's too.
func accountOptions(cfg config.Config, log *slog.Logger) accounts.Options[domain.User] {
	return accounts.Options[domain.User]{Account: func(u *domain.User) *accounts.Account { return &u.Account },
		Hasher: security.NewBcryptHasher(0), Log: log, NewID: ids.New, Name: "kipitchat", AppURL: cfg.AppURL,
		AuditRetention: cfg.AuditRetention}
}

func homeProvider(issuer string) *accounts.Provider {
	return &accounts.Provider{Name: hostOf(issuer), Issuer: issuer}
}

// wire builds the app on an open store: the use cases, the API and the web app behind the real-IP and
// security-header middleware. Connected to kipitid, its sync runs until ctx ends.
func wire(ctx context.Context, cfg config.Config, st *sqlite.Store, sender domain.PushSender, log *slog.Logger) (wired, error) {
	opts := accountOptions(cfg, log)
	opts.SetupToken, opts.SetupTokenName, opts.Registration = cfg.SetupToken, "KIPITCHAT_SETUP_TOKEN", cfg.RegistrationEnabled
	opts.LocalOff, opts.KeyName, opts.AdminMFAOptional = cfg.LocalLoginOff, "KIPITCHAT_SECRET_KEY", !cfg.AdminMFA
	if v, err := passkeys.New(cfg.AppURL, "kipitchat"); err != nil {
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
	var calls *voice.Service
	// An account going leaves its communities, its call and takes its messages: the members online are told, and those it
	// has a private conversation with.
	g := func(ctx context.Context, id string) func() {
		cs, err := st.Communities(ctx, id)
		ds, derr := st.Directs(ctx, id)
		if err := errors.Join(err, derr); err != nil {
			log.Warn("communities and conversations of an account going", "err", err)
		}
		return func() {
			calls.DropUser(id)
			for _, c := range cs {
				hub.Publish(context.WithoutCancel(ctx), c.ID, ws.MemberRemove,
					map[string]any{"community_id": c.ID, "user_id": id, "erased": true}, id)
			}
			for _, d := range ds {
				if d.UserID != "" {
					hub.ToUser(d.UserID, ws.MemberRemove, map[string]any{"community_id": "", "user_id": id, "erased": true})
				}
			}
		}
	}
	toldFriends := func(ids ...string) {
		calls.DropUnfriended(context.WithoutCancel(ctx), ids...)
		for _, id := range ids {
			hub.ToUser(id, ws.Friends, struct{}{})
		}
	}
	fr := social.NewService(friendships{st, toldFriends}, time.Now)
	puller, err := connect(ctx, cfg, st, log, friendships{sqlite.SyncedFriendships{Store: st}, toldFriends}, func(ids []string) { hub.Recheck(ctx, ids) }, g)
	if err != nil {
		return wired{}, err
	}
	if cfg.OIDCIssuer != "" {
		opts.Home = homeProvider(cfg.OIDCIssuer)
		log.Info("OpenID Connect sign-in on", "issuer", cfg.OIDCIssuer, "local_login", !cfg.LocalLoginOff)
	}
	if puller != nil {
		opts.Kipitid = kipitid.Kipitid{Puller: puller, Links: st}
	}
	// Sessions ended here (a sign-out, a ban, a deletion) close their sockets, and so their calls, at once.
	opts.OnSessionsEnded = func(ctx context.Context, id string) { hub.Recheck(ctx, []string{id}) }
	acc := accounts.New[domain.User](users.Repo{AccountRepository: telling{st, g}, Connected: puller != nil}, opts)
	if err := acc.InitAuth(ctx); err != nil {
		return wired{}, err
	}
	cs := communities.NewService(st)
	var gp domain.GIFProvider // none: GIFs off
	if cfg.GIFAPIKey != "" {
		if gp, err = klipy.New(cfg.GIFAPIKey, cfg.GIFAPIURL); err != nil {
			return wired{}, err
		}
		log.Info("GIFs on, through KLIPY")
	}
	gs := gifs.NewService(gp, log)
	ds := directs.NewService(st)
	disk := pictures.Dir(cfg.PicturesPath())
	var store domain.PictureStore = disk
	if s := cfg.S3; s != nil {
		if store, err = pictures.NewS3(pictures.S3Config{Endpoint: s.Endpoint, Bucket: s.Bucket, AccessKey: s.AccessKeyID,
			SecretKey: s.SecretAccessKey, Region: s.Region}, disk); err != nil {
			return wired{}, err
		}
		log.Info("pictures and files in S3", "endpoint", s.Endpoint, "bucket", s.Bucket)
	}
	ms := messages.NewService(st, st, st, cs, ds, gs, store, st, cfg.MaxFile)
	room, err := openVoice(ctx, cfg, log)
	if err != nil {
		return wired{}, err
	}
	var pushes *push.Service
	calls = voice.NewService(room, st, cs, ds, cfg.MaxScreens, voice.Events{
		State: func(p domain.Participant) {
			hub.Publish(context.WithoutCancel(ctx), p.ChannelID, ws.VoiceState, p, "")
		},
		Left: func(community, channel, user string) {
			hub.Publish(context.WithoutCancel(ctx), channel, ws.VoiceLeft,
				map[string]string{"community_id": community, "channel_id": channel, "user_id": user}, "")
		},
		Ring: func(p domain.Participant) { pushes.Call(p.ChannelID, p.UserID) },
		Missed: func(p domain.Participant) {
			m, err := ms.Missed(context.WithoutCancel(ctx), p.UserID, p.ChannelID)
			if err != nil {
				if !domain.IsKind(err, domain.ErrNotFound) && !domain.IsKind(err, domain.ErrForbidden) { // parted meanwhile
					log.Error("missed call not saved", "channel", p.ChannelID, "err", err)
				}
				return
			}
			pushes.Message(m.ID) // first: who sees the message can count on its push being queued
			hub.Publish(context.WithoutCancel(ctx), m.ChannelID, ws.MessageNew, m, "")
		},
	})
	hub = ws.New(ws.Options{
		Authenticate: func(ctx context.Context, token string) (string, string, string, error) {
			u, _, err := acc.CheckSession(ctx, token)
			return u.Name, u.Picture, u.AvatarID, err
		},
		Audience: cs.Audience,
		Typing:   ms.Typing,
		Voice:    calls,
		Log:      log})
	if cfg.LinkPreviews {
		var own []netip.Addr // a container's host: not on its own interfaces
		if ip, err := netip.ParseAddr(cfg.PublicIP); err == nil {
			own = append(own, ip)
		}
		ms.PreviewLinks(linkpreview.New(own, cfg.LinkPreviewTestAddr), func(m domain.Message, p domain.Preview) { hub.Preview(ctx, m, &p) })
		log.Info("link previews on: the server reads the pages people link to")
	}
	go ms.Run(ctx, log) // once the hub is there, for it to tell
	pushes = push.NewService(push.Options{Subs: st, Settings: st, Sender: sender, Secrets: opts.Secrets, AppURL: cfg.AppURL,
		ExternalOnly: cfg.LocalLoginOff, Log: log, Watching: hub.Watching})
	go pushes.Run(ctx)
	services := httpdelivery.Services{Accounts: acc, Users: users.NewService(st, puller != nil), PasskeysOff: opts.Passkeys == nil,
		Communities: cs, Channels: channels.NewService(st, cs), Directs: ds, Messages: ms, Hub: hub, Push: pushes,
		Voice: calls, GIFs: gs, Web: web.Dist(), Social: fr}
	app := wired{wait: func() { acc.Wait(); pushes.Wait() }, sweep: ms.SweepPictures}
	if puller != nil {
		// A sync, then the links kipitid didn't take yet: they need kipitid's people here first.
		app.sync = func(ctx context.Context) error {
			if err := puller.Sync(ctx); err != nil {
				return err
			}
			return acc.FinishLinks(ctx)
		}
		services.Poke = puller.Poke
		services.FriendsOn, services.Picture = true, puller.Picture
		services.Theme = puller.Theme
		people := st.People(cfg.OIDCIssuer)
		services.Trips = apps.New(newKipitid(cfg), apps.People{Subject: people.Subject, User: func(ctx context.Context, subject string) (domain.User, error) {
			id, err := people.UserID(ctx, subject)
			if err != nil {
				return domain.User{}, err
			}
			return st.GetUser(ctx, id)
		}}, log)
		services.Social = kipitid.Friends{Friends: puller.Friends(fr), People: st.People(cfg.OIDCIssuer)}
		go func() {
			if err := app.sync(ctx); err != nil && ctx.Err() == nil {
				log.Warn("kipitid's first sync", "err", err)
			}
			puller.Run(ctx, func(err error) { log.Warn("kipitid sync", "err", err) })
		}()
	} else if services.FriendsOn, err = st.Left(ctx); err != nil { // kipitid's until it left, kipitchat's own since
		return wired{}, err
	}
	mux := http.NewServeMux()
	api := httpdelivery.New(services, cfg, log)
	mux.Handle("/api/", api)
	mux.Handle("GET /{$}", api) // the home page or the app, by the session
	mux.HandleFunc("GET /robots.txt", httpdelivery.Robots(cfg.AppURL))
	mux.HandleFunc("GET /sitemap.xml", httpdelivery.Sitemap(cfg.AppURL))
	mux.Handle("/", web.Handler())
	app.handler = httpdelivery.RealIP(cfg.RealIPHeader, cfg.TrustedProxies)(httpdelivery.SecureHeaders(mux, cfg.CookieSecure))
	return app, nil
}

// noSecondFactor logs, as an error, a server where admins can't open the admin pages: they need a second factor, and
// none can be set up here. kipitchat starts all the same, as kipitid does: members aren't held back. With local login
// off, admins are the provider's, and its second factor counts; with KIPITCHAT_ADMIN_MFA=false they need none.
func noSecondFactor(opts accounts.Options[domain.User], log *slog.Logger) {
	if opts.Secrets == nil && opts.Passkeys == nil && !opts.LocalOff && !opts.AdminMFAOptional {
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
