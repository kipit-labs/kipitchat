<p align="center"><img src="web/public/icon.svg" alt="" width="96"></p>

<h1 align="center">kipitchat</h1>

<p align="center">
  <b>Self-hosted chat that stays small.</b><br>
  Communities with text and voice channels, live messages, mentions that push to your phone.
</p>

<p align="center">
  <a href="https://kipit-labs.github.io/kipitchat/">Website</a> ·
  <a href="https://kipit-labs.github.io/kipitchat/demo/">Demo</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/design.md">Design</a>
</p>

One Go binary with SQLite and the React app embedded, in the spirit of Discord, installed as a PWA on phones and
desktops. One instance holds many communities. Invite-only unless you open registration, English and French.

**Status: v1 features done.** Accounts work (first admin, sign-in, kipitid sign-in and its people sync, invites,
profile), and so do communities (create one, invite people by link, roles, kicks and bans, text and voice channels, private ones too),
messages (send, with a picture, a file or neither, with a preview of its link if turned on, reply, react, edit and delete in a text channel, live over a WebSocket, with typing, a
small markdown, history and search), unreads (mentions and unread channels on the rail, the channel list and the tab's title, synced across
tabs), private messages and calls between kipitid friends, blocking someone, Web Push of mentions or every message, by notify level, and voice (join a voice channel, mute, deafen,
push-to-talk, a ring around who talks, share your screen), on desktop and phone layouts. It installs from the home screen, opens with
no signal and says so, and its memory is measured by `make bench-memory`; see [docs/design.md](docs/design.md) for
the plan and the numbers.

## Screenshots

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/desktop-dark.png">
  <img alt="A community on desktop: the rail with unread badges, the channels, a conversation with a reply, a mention and markdown, and the members" src="docs/screenshots/desktop-light.png">
</picture>

<table>
  <tr>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/channels-dark.png">
  <img alt="A community's text and voice channels, an unread mention on one, beside the rail of communities" src="docs/screenshots/channels-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/chat-dark.png">
  <img alt="A text channel on a phone: messages with a reply, a mention, bold, italics, code and strikethrough" src="docs/screenshots/chat-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/voice-dark.png">
  <img alt="A voice channel with three people, a ring around the two talking, one muted, and the mute, deafen, leave and push-to-talk buttons" src="docs/screenshots/voice-light.png">
</picture></td>
    <td width="25%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/members-dark.png">
  <img alt="The community's members: the owner, an admin, then the others" src="docs/screenshots/members-light.png">
</picture></td>
  </tr>
  <tr>
    <td align="center"><sub>Communities, text and voice channels</sub></td>
    <td align="center"><sub>Replies, mentions and a small markdown</sub></td>
    <td align="center"><sub>Voice, with a ring around who talks</sub></td>
    <td align="center"><sub>Members and their roles</sub></td>
  </tr>
</table>

## Quick start

```sh
docker compose up --build
docker compose logs kipitchat | grep setup_token
```

Open http://localhost:8080, paste the setup token and create the admin account. Admin pages need a second factor:
set `KIPITCHAT_SECRET_KEY` for authenticator apps, or use a passkey (`KIPITCHAT_ADMIN_MFA=false` lifts it). Invite people from **Admin → Invites**: each
invite is a link that works once, for 7 days. Set `KIPITCHAT_REGISTRATION_ENABLED=true` to let anyone sign up too.

For development, run `make dev-api` and `make dev-web` side by side, then open http://localhost:5173 (Vite proxies
`/api` to the Go server on :8080). The setup token is in the `make dev-api` output.

**The home page.** Signed out, `/` is a home page saying what kipitchat is; signed in, it is the app. It is
prerendered at build time (`web/home.html`, `web/src/home/`, `web/scripts/prerender.mjs`), once per language and with
or without "Create an account", so no React ships with it; the server picks the page
(`internal/delivery/http/home.go`): by the language chosen on it (the `lang` cookie, the app's too) or else
`Accept-Language`, and by whether anyone may sign up now. Before the first admin's setup and after a failed sign-in at
the provider, `/` is the app, which has something to say. Sign-in is at `/login`. `robots.txt` and `sitemap.xml` come
from `KIPITCHAT_APP_URL`. On the Vite dev server it is `/home.html` (`?lang=fr`, `&open`), and `/` the app.
`web/public/og.png` is a screenshot of its hero.
The [website](https://kipit-labs.github.io/kipitchat/) is the same page without the ways to sign in, published from `main` (`web/scripts/pages.mjs`).

## Configuration

Environment variables, all optional:

| Variable | Default | What |
|---|---|---|
| `KIPITCHAT_ADDR` | `:8080` | Listen address for the app and API. |
| `KIPITCHAT_DATA_DIR` | `/data` | Holds `kipitchat.db` and `pictures/`, the pictures and files people send. Local disk only, never NFS/SMB. [Back up](#backups) both. |
| `KIPITCHAT_MAX_FILE_MB` | `25` | How large a file other than a picture may be, `1024` at most; `0` takes no files but pictures (10 MB at most, whatever this says). A proxy in front must let as much through. See **Files and the disk** below. |
| `KIPITCHAT_S3_ENDPOINT` | none | An S3-compatible server (Garage, RustFS, MinIO, R2, AWS…), e.g. `http://garage:3900`: the pictures and files people send are then kept there, not in the data directory. See **Pictures and files in S3** below. |
| `KIPITCHAT_S3_BUCKET`, `KIPITCHAT_S3_REGION` | `kipitchat`, `us-east-1` | The bucket, which kipitchat doesn't create: keep it private. The region must be the server's own (`garage` for a default Garage). |
| `KIPITCHAT_S3_ACCESS_KEY_ID`, `KIPITCHAT_S3_SECRET_ACCESS_KEY` | none | Required with an endpoint; they need to put, get and delete objects under `pictures/`, nothing else. |
| `KIPITCHAT_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `KIPITCHAT_APP_URL` | `http://localhost:<port>` | Public URL, used in invite links, the home page's canonical and Open Graph links, and the sitemap. Passkeys are bound to its host name: they are off at an IP address, and browsers need HTTPS (or localhost). |
| `KIPITCHAT_COOKIE_SECURE` | `true` with an `https://` app URL, else `false` | Secure `__Host-` session cookie and HSTS. Set `false` only to test over plain HTTP. |
| `KIPITCHAT_REGISTRATION_ENABLED` | `false` | `true` lets anyone create an account once the admin exists; invites work either way. With email on, a sign-up confirms its address by a link first. |
| `KIPITCHAT_SETUP_TOKEN` | random | Token required to create the first admin, instead of the one printed in the logs. |
| `KIPITCHAT_SECRET_KEY` | none | Needed by admins: any long random string, sealing the authenticator apps' keys and the Web Push key in the database. Admin pages need a second factor; without this key only a passkey can be one, and passkeys need `KIPITCHAT_APP_URL` at a host name (HTTPS or localhost). With neither, kipitchat logs an error at start and no admin can open the admin pages. Keep it: changing it breaks the authenticator apps turned on, and pushes. |
| `KIPITCHAT_ADMIN_MFA` | `true` | `false` lets admins without a second factor use the admin pages: the password of one is then all it takes. An admin who has a second factor still passes it. Only the exact word `false` turns it off. With kipitid, whose own setting says whether an admin without a second factor is an admin of its apps at all, the stricter of the two holds. |
| `KIPITCHAT_AUDIT_RETENTION_DAYS` | `365` | How many days the audit log is kept. Older events are deleted for good, once a day, but each account's last sign-in. `0` keeps it for ever. |
| `KIPITCHAT_REAL_IP_HEADER` | none | Header a reverse proxy puts the client IP in (`CF-Connecting-IP`, `X-Forwarded-For`). Needs `KIPITCHAT_TRUSTED_PROXIES`. |
| `KIPITCHAT_TRUSTED_PROXIES` | none | Comma-separated CIDRs or IPs allowed to set that header. |
| `KIPITCHAT_SMTP_HOST` | none | The SMTP server email goes through. Set, invites are emailed, "Forgot password?" mails a one-hour reset link, and a new email address is confirmed by a link sent to it; unset, no email at all: a new address is taken at once. |
| `KIPITCHAT_SMTP_PORT`, `KIPITCHAT_SMTP_SECURITY` | `587`, `starttls` | `starttls` (587), `tls` (465) or `none` (a relay on the same network, never with a password). |
| `KIPITCHAT_SMTP_USERNAME`, `KIPITCHAT_SMTP_PASSWORD` | none | The sign-in, if the server wants one (PLAIN or LOGIN). |
| `KIPITCHAT_SMTP_FROM` | none | The sender, e.g. `kipitchat <chat@example.com>`; required with a host. |
| `KIPITCHAT_OIDC_ISSUER` | none | An OpenID Connect provider to sign in at, e.g. kipitid's `https://id.example.com`. The sign-in page then has a "Continue with id.example.com" button. |
| `KIPITCHAT_OIDC_CLIENT_ID`, `KIPITCHAT_OIDC_CLIENT_SECRET` | none | kipitchat's client at the provider; required with an issuer. Register `<KIPITCHAT_APP_URL>/api/auth/oidc/callback` as its redirect URI, `<KIPITCHAT_APP_URL>/` as its post-logout one and, at kipitid, `<KIPITCHAT_APP_URL>/api/kipitid/poke` as its poke URL. |
| `KIPITCHAT_VOICE_PORT` | `7881` | The voice port, UDP and TCP on the same number: publish both. `0` picks a free one (tests). |
| `KIPITCHAT_PUBLIC_IP` | none | The IPv4 address browsers reach the voice port at, announced as the server's only candidate. Needed whenever the server isn't on the browsers' network as it sees itself (a container, a NAT): without it voice only works where the host's own address is reachable. |
| `KIPITCHAT_GIF_API_KEY` | none | A [KLIPY](https://partner.klipy.com/) app key: turns the GIF picker on. Without it the + menu has no GIFs. See **GIFs** below. |
| `KIPITCHAT_GIF_API_URL` | `https://api.klipy.com` | Another KLIPY API, for tests: GIF files then come only from its own host. |
| `KIPITCHAT_MAX_SCREENS` | `4` | How many screens may be shared at once in calls, on the whole server, `100` at most; `0` turns sharing off. |
| `KIPITCHAT_SCREEN_KBPS` | `2500` | The most a shared screen sends, in kbit/s, from `200` to `20000`: once to the server, then once to each person watching. |
| `KIPITCHAT_LINK_PREVIEWS` | `false` | `true` shows the title, text and picture of the first link of a message under it: the server then opens the pages people link to. See **Link previews** below. |
| `KIPITCHAT_LINK_PREVIEW_TEST_ADDR` | none | An address and port link previews may reach though it isn't public, for tests. Leave it unset: whoever can write a message could make the server open pages there. |
| `KIPITCHAT_LOCAL_LOGIN` | `true` | `false` hides the password form and refuses password and passkey sign-in, setup, invites and resets: the provider is the only way in. The sign-in page then goes straight to the provider, except just after signing out or leaving, or when a sign-in there failed. Linking an account made before still takes its password or a passkey, once. Needs an issuer. |

**Push** needs no setting: the VAPID keys are made on first use and kept in the database, the private one sealed
with `KIPITCHAT_SECRET_KEY` when it is set (keep that key: losing it stops pushes until the `webpush` setting is
cleared and every browser subscribes again). Push services may contact the instance at `KIPITCHAT_APP_URL` when it is
HTTPS; at an http one (localhost) they get a placeholder `mailto:` address, as Apple refuses http. Browsers allow
push over HTTPS (or localhost); on iPhone, in the app added to the home screen. Only the push services of Apple,
Google, Mozilla and Microsoft are accepted.

**Files and the disk**: files are kept as they are sent, with whatever they say of their author, and never expire: they
go with their message. Each person sends 30 pictures and files per 10 minutes at most. Once less than 256 MB is left
free on the data directory's disk, new ones are refused and the rest goes on: messages need little room.

**Pictures and files in S3**: browsers never reach the bucket, kipitchat checks who may see a picture or a file and
passes it on. Each one is made in the data directory first (a picture is checked and cleaned there), then moved to the bucket: when that fails, so does the send. Turned on
later, those already in the data directory stay there and still show. Turned off again, those in the bucket no
longer show, nor are they removed with their messages; copied from `pictures/` in the bucket to `pictures/` in the data
directory, they show again.

**Voice** is an SFU inside the binary (pion): each person sends one Opus stream, the server forwards it to the others
without decoding. All of it goes through `KIPITCHAT_VOICE_PORT`, UDP, or TCP where UDP is blocked; there is no STUN
nor TURN server, so a browser must reach `KIPITCHAT_PUBLIC_IP` on that port directly. Networks that allow only web
ports (80 and 443) out, or only a web proxy, can't join voice; IPv6-only networks need NAT64, as phone networks have.

**Shared screens** go through the same port. A screen sends up to `KIPITCHAT_SCREEN_KBPS` to the server, which sends as
much to each person watching: 24 of them at 2500 take 60 Mbit/s of upload. Phones can watch but not share.

**Link previews**, once on, have the server open links as they are sent, those of private channels and conversations
too: sites see the server's address, never a reader's, but a link meant to be opened once may be used up. It reaches
public addresses only, on ports 80 and 443, never your network nor its own addresses (`KIPITCHAT_PUBLIC_IP` included),
and doesn't go through a proxy. The sender can remove a preview; it goes by itself after 30 days.

**Trips** are [kipitrip](https://github.com/kipit-labs/kipitrip)'s: with both connected to the same kipitid, a link to a trip, or to a hike or a poll of it,
shows as a card under the message, a poll to answer right there, and **+ → Show a trip** sends one. An admin turns it on in kipitid: *Manage apps* →
kipitchat → *Use other apps* → kipitrip: *See and change*, or *See* to leave answering polls to kipitrip. Each reader's card is asked for them, and nothing of it is kept here:
someone who isn't in the trip sees that it is private, not its name. kipitrip was called kipitogether up to 0.12: both work.

A photo sent in a message can go in a trip's album too, when its sender ticks the box: the album gets the file as it was
picked, with the time and place its camera wrote in it, while the message keeps its smaller copy. Albums are
[kipitdocs](https://github.com/kipit-labs/kipitdocs)'s: let kipitchat *See and change* it as well. A proxy in front must let 50 MB through.

**GIFs** come from KLIPY, through the server only: it searches for the picker and streams the GIFs' files, so
browsers never reach KLIPY and viewers' addresses stay with the instance. It fetches files only from KLIPY's media
hosts (`static*.klipy.com`, https, redirects included, never an address inside the network), 8 MB at most each, and serves them to signed-in people only,
30 searches and 600 files a minute each. A message holds the GIF's KLIPY slug and size, found by the server: no
client-given URL ever shows. Get a key at <https://partner.klipy.com/> (API Keys → Add Platform; a test key allows 100
requests an hour, ask for production in the panel). KLIPY's terms ask for prior written approval of server-side
requests, proxying and caching (developers@klipy.com): ask before turning it on for real use, naming the points
`docs/design.md` (GIFs) lists: the proxy, the hour browsers keep a file, the URLs kept in memory, no ads, no
filtering.

**Accounts.** Sign-in, sign-up, invites, password resets, passkeys, authenticator apps with recovery codes, browsers
signed in, members, bans and the audit log are the shared accounts module of kipitid
(`github.com/kipit-labs/kipitid/accounts`, its routes `accountshttp`) and its pages (`@kipit-labs/accounts`), as in
every kipit app. Admin pages need a second factor from the last 15 minutes, unless `KIPITCHAT_ADMIN_MFA=false`. Over
HTTPS the cookies are `__Host-` ones (`__Host-kipitchat_session`).

**Audit log.** In the admin's menu, **Audit log** lists sign-ins, failed ones, bans and other security
events of the last year, to filter; `KIPITCHAT_AUDIT_RETENTION_DAYS` keeps them longer, or less.

**Signing in with kipitid.** The first sign-in makes the account and links it to the provider's issuer and subject.
The `groups` claim makes the person admin or not, for that session only: `admin`, or `<client ID>:admin` (with the
client ID `kipitchat`, `kipitchat:admin`). Admin pages need the provider's word that a second factor passed (`amr`
holding `mfa`), unless `KIPITCHAT_ADMIN_MFA=false`. Whoever a provider's `groups` claim puts in those groups is a kipitchat admin, so with another IdP make
sure only your admins can be in them. Signing out of kipitchat signs out of the provider too. A first sign-in with
the email of an account made here lands on "Link your existing account", which takes that account's password or a
passkey, once.

**What kipitid sends, and kipitchat honours.** When the issuer is kipitid (its discovery names
`kipitid_changes_endpoint`), kipitchat keeps a copy of kipitid's people: it pulls kipitid's changes at start, every 5
minutes and when kipitid pokes `POST /api/kipitid/poke` (public, it carries nothing). From them:

- **Profile:** the name and language of an account kipitid made or linked are kipitid's. `PATCH /api/me` refuses them
  (`profile_at_provider`), and the account page links to kipitid's (`<issuer>/account?from=<client ID>`).
- **Ban:** a ban at kipitid ends the person's sessions here and starts no new one until it is lifted.
- **Sign-out everywhere:** ends the sessions made before it, and a sign-in kipitid made before it starts none.
- **Sign-out of one kipitid session:** ends only the sessions signed in from it (the ID token's `sid`) and those that
  kept none.
- **Deletion:** deleting the account at kipitid deletes the user here, with everything of theirs; a snapshot after
  kipitid is restored does too.
- **Picture:** kipitid keeps the files; kipitchat shows them through its own `/api/social/people/{id}/picture`, so
  browsers never call kipitid. Without kipitid, or without a picture, everyone has the avatar made from their id: the one at kipitid when they
  are linked to it, so it is the same in every app.
- **Friendships:** kipitchat keeps a copy. Friend requests made here go to kipitid, and those made in another app come
  here. A server never connected to kipitid has no friends, and no private messages, which are between friends.
- **Blocks:** the same in every app, both ways, once both people are linked to kipitid. On a server without kipitid, or
  with an account not linked to it, they are kept here, and go to kipitid with the friendships once linked. This needs
  kipitid 0.10.0; an older one knows neither blocks nor pictures, and blocking someone linked to it fails.
- **Theme:** kipitchat can wear kipitid's (0.12.0 or later). "Use this server's theme" on kipitchat, in Admin › Apps at
  kipitid, gives it the colours, corners, font and density set there, within 5 minutes and at the next page load. Off,
  or alone, it has its own.

Every person of kipitid's world is a user here, with no email until they sign in; they don't count as members.
Deleting your account in kipitchat while linked to kipitid only leaves kipitchat: you stay a person of kipitid's world,
and signing in again brings you back as the same user. A database kipitid's sync wrote refuses to start without
kipitid as its issuer until kipitchat leaves it (below), since its bans and deletions would stop arriving. If kipitchat can't reach the issuer at start
to tell whether it is kipitid, it waits, logging each try, and doesn't start if it still can't after 2 minutes.

**Leaving kipitid.** One command takes kipitchat off kipitid and keeps everyone, with their communities, roles, private
messages and friends. It asks kipitid nothing, so it works once kipitid is gone.

1. Stop kipitchat and back up its data folder (`kipitchat.db`, and `kipitchat.db-wal` if there is one). One left running
   lets no one in from kipitid once the command is done, not even a sign-in under way, and closes the open pages of those
   signed out within 30 seconds.
2. With the `KIPITCHAT_OIDC_*` settings still there, run it with the email of the person who will be admin. They must
   have signed in to kipitchat before:

   ```sh
   docker compose run --rm kipitchat leave-kipitid ana@example.com
   ```

   It deletes old audit events too: run it with the server's `KIPITCHAT_AUDIT_RETENTION_DAYS`, if set.

3. Remove `KIPITCHAT_OIDC_ISSUER`, `KIPITCHAT_OIDC_CLIENT_ID`, `KIPITCHAT_OIDC_CLIENT_SECRET` and `KIPITCHAT_LOCAL_LOGIN`
   from the settings, and start kipitchat. Started with them, it connects to kipitid again: run the command again.
4. The admin opens the link the command printed, within 24 hours, and chooses a password. Run again, the command gives a
   new link. The admin pages need a second factor made here: see `KIPITCHAT_SECRET_KEY`.
5. On the **People** page, everyone marked *Pending* has no way in yet: *Password link* makes theirs. Someone who had
   never signed in here types their email with it.

Everyone who signed in at kipitid is signed out; kipitid's other admins become members (their roles in communities stay),
and its bans are kipitchat's, for an admin to lift. Friends and blocks are kipitchat's own from then on, and pictures go: only kipitid has the
files. A command refused or
interrupted changes nothing.

To come back, set the same issuer again and restart. Whoever has no password or passkey here signs in at kipitid as
before; the others are asked to link their account once, and until then kipitid's copy of them shows beside it. Profiles
are kipitid's again, and so are friendships and blocks: those made meanwhile go to kipitid, and one removed meanwhile
comes back if kipitid still has it. A ban taken over when leaving stays until an admin lifts it here too.

## Backups

Everything is in `KIPITCHAT_DATA_DIR`: the database, `kipitchat.db`, and `pictures/`, the pictures and files people send, which
no copy of the database holds. Back up both, the database first (`sqlite3 kipitchat.db "VACUUM INTO 'copy.db'"` while
it runs), then `pictures/`; its files never change, so new ones are enough. Without its file, a message says its
picture is unavailable, or its file can't be downloaded. With [S3](#configuration), the bucket is what to back up, and `pictures/` only if it holds some from before. The `kipitchat.db.pre-migrate-*` copies made before an upgrade hold no pictures either.

## Architecture

Clean architecture: dependencies point inward, `domain` has no framework imports. depguard in `.golangci.yml`
enforces the layers.

```
cmd/kipitchat/             composition root: wire(), the HTTP server, the leave-kipitid command
internal/
  domain/                  entities, repository ports, coded errors
  usecase/users/           kipitchat's own profile rules (name, language)
  usecase/communities/     communities, members and roles, kicks, bans, invite links
  usecase/channels/        a community's channels, and who is in the private ones
  usecase/directs/         private conversations: between friends, who may write
  usecase/messages/        a channel's messages: send, edit, delete, reply, history, typing, mentions, unreads
  usecase/push/            Web Push of messages: subscriptions, the queue and its workers
  usecase/voice/           who is in which voice channel or friends' call: joins, ringing, shared screens, the limits, mute and deafen, drops on a kick or ban
  usecase/limit/           the per-person rate limiter
  infrastructure/
    sqlite/                bun models, repositories, goose migrations (WAL, one connection, snapshot before upgrades)
    kipitid/               kipitid's world for the accounts module: links, and the friend actions sent to it
    apps/                  asks kipitrip for trips, and gives kipitdocs their photos, as the person
    linkpreview/           reads the pages people link to, from public addresses only
    pictures/              the pictures, without their metadata, and other files, on the local disk or in S3
    webpush/               the Web Push sender (RFC 8291, VAPID), as kipitfit
    sfu/                   the voice SFU (pion): one UDP and TCP port, audio and shared screens forwarded, audio levels read
  delivery/http/           handlers, the accounts module's routes (accountshttp), kipitid sign-in, security headers
  delivery/ws/             the WebSocket hub: sockets per person, events to those in a channel or a community, typing, voice signalling
  config/                  KIPITCHAT_* settings
web/                       React app (src/features/<area>, src/lib), the home page (src/home); web/embed.go embeds web/dist
```

## API

JSON over HTTP with a session cookie (`kipitchat_session`, `__Host-kipitchat_session` over HTTPS). Mutations from
another origin are refused. In the Auth column, member, admin and owner are roles in the community: anyone else,
banned and kicked people included, gets `404 not_found` for it, and a member short of the role `403 not_allowed`. A
private channel is `404 not_found` for a member not in it. Errors answer `{"error": "...", "code": "...", "params": {...}}`; the app shows
`errors.<code>` from its catalogs.

| Method | Path | Auth | Does |
|---|---|---|---|
| GET | `/` | none | The home page, or the app for the signed-in; `?lang=en` or `fr` keeps that language and comes back. |
| GET | `/api/health` | none | 204 when up. |
| GET | `/api/auth/state` | none | The accounts module's state (`setupRequired`, `registrationOpen`, `emailEnabled`, `passkeys`, `localOff`, `user?`, `adminAccess?`, `mfa?`…) with `oidc?`, the provider's issuer URL, `account?`, its account page when it is kipitid, `theme?`, the look kipitid's admin has the app take, `gifs?`, true when the GIF picker is on, `max_file?`, the largest file taken in bytes, left out when none is, and `screens?`, whether a screen may be shared in a call. |
| | `/api/auth/…`, `/api/me/…`, `/api/invites/…`, `/api/admin/users…`, `/api/admin/invites…`, `/api/admin/groups`, `/api/admin/audit` | | The accounts module's routes (`accountshttp`, see its `routes.go`): setup, sign-in, sign-up and its email check, resets, recovery, changing the email, second factors, passkeys, sessions, invites, members, bans, the audit log. |
| POST | `/api/auth/logout` | none | Ends the session: `204`, or `200` `{redirect}` for a session signed in at the provider, where the page sends the browser to sign out there too. |
| GET | `/api/auth/oidc/start` | none | `?next=/page`: sends the browser to the provider to sign in. |
| GET | `/api/auth/oidc/callback` | the provider's code | Signs in or makes the account, then lands on `next`; the email of an account made here lands on `/link-account`; a failure lands on `/?external_error=<code>`. |
| PATCH | `/api/me` | session | `{name?, language?}`: language `""` (follow the browser), `en` or `fr` (`invalid_language`). Connected to kipitid, an account linked to it edits them there: `403` `profile_at_provider`. |
| DELETE | `/api/me` | session | The module's (`{password}`, or a fresh sign-in at kipitid for an account it made: `reauth_required`): deletes your account and signs you out; connected to kipitid, a linked account leaves kipitchat instead. `last_admin` for the last admin. |
| POST | `/api/kipitid/poke` | none | Connected to kipitid: kipitid saying its people changed; `202`, and kipitchat pulls. |
| GET | `/api/communities` | session | Your communities, in the order you joined, each with your `role`. |
| POST | `/api/communities` | session | `{name}` (1 to 100 characters): a community you own, with a first text channel, `general`. |
| GET | `/api/communities/{id}` | member | The community, your `role` and the `channels` you are in, in order. |
| PATCH | `/api/communities/{id}` | admin | `{name}`. |
| DELETE | `/api/communities/{id}` | owner | Deletes it with its channels, members, bans and invites. |
| GET | `/api/communities/{id}/members` | member | The members: the owner, the admins, then the others, by name. |
| PATCH | `/api/communities/{id}/members/{user}` | admin | `{role}`: `member`, `admin` or, for the owner, `owner` (hands the community on; the old owner stays admin). Only on someone you outrank, never above your own role. |
| DELETE | `/api/communities/{id}/members/{user}` | admin, or yourself | Kicks someone you outrank (they may join again), or leaves; the owner can't leave (`owner_cannot_leave`). |
| GET | `/api/communities/{id}/bans` | admin | The bans. |
| PUT DELETE | `/api/communities/{id}/bans/{user}` | admin | `{reason?}`: bans a member you outrank (out of the community, can't join again), or lifts the ban; `not_found` for someone not a member. |
| GET POST | `/api/communities/{id}/invites` | admin | The invites that still let people in; make one: `{max_uses?, expires_in?}` (0 for no limit; up to 1000 uses and 30 days, in seconds). An invite is revoked for good when its maker stops being an admin (demoted, kicked, banned, gone). |
| DELETE | `/api/communities/{id}/invites/{code}` | admin | Revokes it. |
| GET | `/api/invites/{code}` | none | The invite link's preview: `{name, members, community_id?}`, `community_id` for a member already in it; `community_invite_invalid` once used up, expired or revoked; `too_many_attempts` after 30 codes that don't exist from one network in 15 minutes. |
| POST | `/api/invites/{code}` | session | Joins (`banned_from_community` for a banned person); a member already lands in it without using the invite. 10 tries an hour per person (`rate_limited`). |
| POST | `/api/channels` | admin | `{community_id, kind, name, private?}`: `kind` `text` or `voice`; added last. A `private` one is seen by the owner, the admins and the members added to it. |
| PATCH DELETE | `/api/channels/{id}` | admin | `{name}`; or deletes it. |
| GET | `/api/channels/{id}/members` | member | Who is in the channel, as the community's members; `added` for those added to a private one, an admin among them staying in without the role. |
| PUT DELETE | `/api/channels/{id}/members/{user}` | admin | Adds a member of the community to a private channel, or takes them out of it, their call there too; the owner and the admins are always in it. |
| PUT | `/api/communities/{id}/channels/order` | admin | `{ids}`: every channel of the community once, in the new order; `not_found` for a channel not of the community. |
| GET | `/api/directs` | session | Your private conversations, the latest first, then your friends without one: `[{channel_id, user_id, name, picture?, avatar_id?, friends, joined, last_message_id}]`; `picture`, here and wherever a person shows, is its version, left out without one, and `avatar_id` their id at kipitid, which their avatar is drawn from, left out for an account not linked to it. |
| PUT | `/api/directs/{user}` | session | Your conversation with a friend, made when there is none (`not_friends` for anyone else). Its `channel_id` takes the `/api/channels/{id}/…` message routes below; writing there needs you to be friends still. |
| GET | `/api/directs/voice` | session | Who is in the calls of your private conversations, as below; `ringing` is who calls and has no answer yet. |
| GET | `/api/communities/{id}/voice` | member | Who is in its voice channels you are in: `[{community_id, channel_id, user_id, name, picture?, muted, deafened, talking, ringing, sharing}]`, by channel then by who came first. Joining, leaving, mute and deafen go over the WebSocket (`voice.*` frames). |
| GET | `/api/channels/{id}/messages` | member | 50 messages, oldest first: the newest, or `?before={msg}` / `?after={msg}`. Deleted ones are left out; a voice channel is `not_found`. One with `missed_call`, in a private conversation, is no text but a call of its author's the other person missed. |
| POST | `/api/channels/{id}/messages` | member | `{nonce, body, gif?, reply_to?}`: body 1 to 4000 characters (`invalid_message`), or a GIF by its KLIPY slug and no body (`invalid_gif` for one KLIPY hasn't, `gifs_off` without a key; looking it up counts as one of your GIF searches, not a send), a reply to a message of the channel. `201` with the message, or `200` with the same one for a nonce sent there before. 5 per 5 s per channel, 10 across channels (`rate_limited`). |
| POST | `/api/channels/{id}/pictures` | member | Sends a message with a picture: a `multipart/form-data` of `message`, the JSON above without `gif` and whose `body` may be empty, then `picture`, the file. JPEG, PNG, WebP or GIF (`invalid_picture`), 10 MB (`picture_too_big`), 50 megapixels and 12 000 pixels a side (`picture_too_large`) at most; 30 per 10 minutes besides the messages' limits. Answers as above. |
| GET | `/api/channels/{id}/pictures/{msg}` | member | The picture of a message, without the metadata it was sent with. |
| POST | `/api/channels/{id}/files` | member | Sends a message with another file: as with a picture, the second part being `file`, with its name. `KIPITCHAT_MAX_FILE_MB` at most (`file_too_big` with `max_mb`; `files_off` at 0), counted with the pictures. Either is refused with `503` `disk_full` when the disk has no room left. The message has `file`: `{name, size}`. |
| GET | `/api/channels/{id}/files/{msg}` | member | The file of a message, always as an attachment of type `application/octet-stream`. |
| PATCH | `/api/channels/{id}/messages/{msg}` | the author | `{body}`, which may be empty beside a picture or a file; a GIF or a missed call can't be edited. |
| DELETE | `/api/channels/{id}/messages/{msg}` | the author, admin | Deletes it; replies to it say it was deleted. |
| GET | `/api/channels/{id}/previews/{msg}` | member | The picture of a message's link preview. The message has `preview`: `{url, site, title, text, picture, picture_id}`, or `null`; it comes after the message, by a `message.preview` frame. |
| DELETE | `/api/channels/{id}/messages/{msg}/preview` | the author | Removes its link preview, for everyone. |
| GET | `/api/trips` | session | The reader's trips in kipitrip: `{url, trips: [{id, name, starts, ends, album}]}`, `album` whether they may add photos to it from here, `null` without one they may use. `409 kipitid_session_over` when they must sign in with kipitid again, `503 trips_unavailable` while it doesn't answer. |
| GET | `/api/trips/{trip}` | session | One in a few words: `{id, name, starts, ends, members: [{id, name, picture, avatar_id}], next: {title, date, starts}, hikes: [{id, name, date, distance_m, gain_m}], polls: [{id, question}]}`, `polls` those still open; `404` when they aren't in it. |
| GET | `/api/trips/{trip}/hikes/{id}` | session | A hike of its plan: as in `hikes`, with `trip` and `outline`, its route drawn small. |
| GET | `/api/trips/{trip}/polls/{id}` | session | A poll of it: `{id, question, trip, dates, options: [{id, starts, ends, yes, maybe, no, mine}], closed, chosen, waiting, can_answer}`; `waiting` are the names of the others who haven't answered it all. |
| PUT | `/api/trips/{trip}/polls/{id}/answers` | session | Your answers, `{<option>: "yes" \| "maybe" \| "no"}`. `409 poll_closed`; `403 trips_read_only` when kipitid lets kipitchat only see the trips. |
| POST | `/api/trips/{trip}/photos` | session | Puts the JPEG or PNG in the body, 50 MB at most, in the trip's album → `204`. One it has already isn't added twice. `404` for a trip whose album you can't add to (`album` in `/api/trips`), `403 album_shut`, `503 album_unavailable`. |
| GET | `/api/gifs` | session | `?q=&page=`: 24 KLIPY GIFs, `[{slug, width, height, title}]`, the trending ones for no `q` (up to 100 characters, pages 1 to 20). 30 a minute per person (`rate_limited`); `gifs_off` without a key. |
| GET | `/api/gifs/{slug}/{file}` | session | A GIF's file, streamed from KLIPY: `sm.webp`, `sm.jpg` (the picker's, animated and still), `md.webp`, `md.jpg` (a message's). Kept by the browser an hour (`private, max-age=3600`). 600 a minute per person, 32 streaming at once in all (`503 gifs_busy` past them). |
| GET | `/api/social/connections` | session | Your friends and requests, `{friends, incoming, outgoing}`; this and `friends/{id}` only when connected to kipitid, or since leaving it |
| GET | `/api/social/people/{id}` | session | A person and how you relate, `{user, relation, …}`. Someone who blocked you reads as anyone who isn't a friend |
| GET | `/api/social/people/{id}/picture` | session | Their picture, a JPEG from kipitid (`?v=` its version, kept by the browser); `not_found` without one |
| GET | `/api/social/blocks` | session | The people you blocked, the latest first |
| PUT DELETE | `/api/social/blocks/{id}` | session | Blocks (a friendship ends) or unblocks someone, who isn't told. `400 self_block`; `503 kipitid_unavailable` as for friends |
| PUT DELETE | `/api/social/friends/{id}` | session | Asks or accepts; unfriends, cancels or declines: at kipitid when connected. `409 friend_not_linked` with an account not linked to it, `503 kipitid_unavailable` when it doesn't take it |
| GET | `/api/unreads` | session | Yours in every text channel of your communities and your conversations (`community_id` `""`): `[{community_id, channel_id, last_read_id, unread, mentions, notify}]`. |
| PUT | `/api/channels/{id}/read` | member | `{last_read_id}`: a message of the text channel; never moves back. Answers your unread there and sends it to your other tabs. |
| PUT | `/api/channels/{id}/notify` | member | `{level}`: `all`, `mentions`, `none`, or `""` to follow the community (`invalid_notify_level`). |
| PUT | `/api/communities/{id}/notify` | member | `{level}`: `all`, `mentions` or `none`; `GET /api/communities/{id}` gives yours as `notify`. |
| GET | `/api/push` | session | `{public_key, devices}`: the VAPID key and your browsers getting pushes. |
| PUT DELETE | `/api/push/subscription` | session | The browser's `PushSubscription.toJSON()` and a `name` (`push_endpoint_invalid` for an unknown push service); pushes go to it while this session lasts, 10 browsers per person. Delete by `{endpoint}`, only your own. |
| GET | `/api/ws` | session | The WebSocket, same origin only: events of your communities, your unreads, the `focus` frame that stops pushes of the channel a tab shows, and voice signalling (see docs/design.md, HTTP API and socket); 8 per person (`too_many_sockets`). |

Passwords: 10 characters minimum, 72 bytes maximum (bcrypt).

## Development

`make test`, `make lint`, `make build` (binary in `bin/`), `make docker`. `make cover` runs every Go test with the race
detector and fails under `COVERAGE_FLOOR`; CI runs it. The end-to-end journeys in `cmd/kipitchat/*_test.go` drive the
real wiring over HTTP on a fresh SQLite database, and `routes_test.go` lists who may call each route. `make e2e`
builds the app and runs the UI tests (`web/e2e`) with Playwright in its Docker image: WebKit at iPhone size and
desktop Chromium, on the real binary, a fresh database and a fake kipitid; voice runs on Chromium only, with its fake
microphone (WebKit has none), on the voice port 8197.

The [demo](https://kipit-labs.github.io/kipitchat/demo/) is this same server built for WebAssembly (`make demo`), running
in the visitor's tab on an in-memory database, with made-up members who answer by script (`web/src/demo`): nothing leaves
the browser, and a reload starts it over. Calls, screen sharing, notifications, GIFs and link previews need a real server,
so it has none. `make e2e-demo` checks it.

`make bench-memory` measures the server's heap, RSS and CPU: idle, with 1 000 sockets, fanning messages out, and the SFU
with 25 people in a voice channel. Rules for contributors (and coding agents) are in [AGENTS.md](AGENTS.md).

## License

MIT.
