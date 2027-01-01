# kipitchat design

A self-hosted chat in the spirit of Discord, made to stay small: communities with text and voice channels, live
messages, mentions that push to your phone. Built on the kipitfit pattern: one Go binary, SQLite, the React app
embedded, voice included in the same process. A PWA, so one app runs on phones and desktops.

| Topic | Decision |
|---|---|
| Backend | kipitfit pattern: Go, SQLite, bun, goose; one process, one replica |
| Instance | one instance holds many communities (one SQLite file, `community_id` on everything) |
| Realtime | one WebSocket per signed-in tab, events fanned out by an in-memory hub |
| Voice | WebRTC, an SFU inside the binary (pion), audio only in v1, signalling over the same WebSocket |
| Client | PWA, React 19 + `@kipit-labs/kipitidy`, desktop and mobile layouts from day one |
| Languages | English + French from day one |
| Accounts | the shared `kipitid/accounts` module (kipitid's own account rules), as kipitid, kipitfit and kipitrek; kipitid sign-in optional |
| Sign-up | invite-only unless the hoster enables registration |
| Colour | orange `#ff9f1c`, slot 7 (the centre dot of the K, where its arms meet) |
| Deploy | one container: HTTP behind a proxy or tunnel, voice on a port of a public IP (see Stack) |
| RAM | budgets checked by tests, client and server (see Memory budgets) |
| GIFs | a picker on KLIPY, searched and streamed through the server only (see GIFs) |

## Screens

Two layouts from one app, chosen by width.

- **Desktop (≥ 1024 px)** — four columns: community rail (icons; a mark at its
  edge, short for something unread, long for the one open), channel list (text channels, then voice channels
  with who is in each), the channel, member list (toggleable). Voice controls dock at the bottom of the channel list,
  and of every other page, while connected (mute, deafen, the microphone's panel, leave); not on the call's own page,
  which has them. A community opens on the channel last open there on this device, else on its first text channel; the
  address is replaced, so Back leaves the community. localStorage keeps those channels' ids for the person signed in
  only, and forgets them at sign-out.
- **Tablet (from 768 px)** — the desktop's rail, channel list and channel side by side; the members in a dialog behind
  their button. Below, the phone's.
- **Phone (390×844 first)** — one column at a time: communities and channels on the first screen, a channel full
  screen, members behind a button. The voice bar sits at the foot of the channel list and of every other page
  while connected, and in a strip at the top of an open channel or conversation; the voice channel's own page has the
  controls, push-to-talk a wide button to hold. Any other page has the way back over it, always in reach, which leads one
  level up (the admin pages to home, a community's settings to its channels, from their top bar).
- **What went away** — a community you were taken out of while it was open says so, by its name; an address to a channel
  that is gone or isn't for you, and an invite that stopped working, say it too, each with a way out. A community loads
  with its columns in place.
- **Home (`/`)** — your private messages, the communities staying on the rail: the way to the friends page, then the
  conversations, the latest first, with how many messages wait (on the rail too), then the friends without one. From
  768 px the open conversation (`/d/<channel>`) sits beside them; on phones it is full screen. With no friend, it
  leads to adding one; without kipitid, it says why there is none and leads to making a community. With no community
  either, it says how to start: an invite link, a community of one's own, a friend. A conversation's
  header has the call button; its call sits over the messages (the two people, or the one called until they
  answer, the voice channel's controls); declined or unanswered, it says so, and not as an error. A friend calling you
  shows at the top of whatever page or dialog is open, and first in the tab's title, ringing, with Decline and Answer.
- **Channel** — messages oldest at top, grouped by author within 5 minutes, day separators. It opens at the first
  message not read, under a "new messages" line, or at the end without any. The line is also drawn for what comes while
  the end isn't on screen or the tab is hidden, never for what you watch come, and goes when you write. A button leads
  back to the newest and says how many are new. Laid out as Discord's: a group's first message has its author's avatar (kipitidy's `PersonAvatar`,
  a critter drawn from their id at kipitid, else the user id, until there are pictures) in a left column, then the name and time; the next ones line up
  under its text, their time in that column on hover or focus. A reply has a one-line quote above it (a curved line
  from the avatar column, the small avatar, name and start of the message replied to); a tap scrolls to it, loading
  it when it isn't, flashes it and takes the focus there. Pointed at or focused, a message shows a small bar on its first
  line, never taller than the row: three reactions, reply, edit when it is yours, and the menu, which has the rest (one
  stop for Tab, the arrows go along it); the first line leaves it room. On a touch screen nothing shows: holding the
  message opens the menu, whose "Copy text" stands in for selecting. A + button has the rest: a picture, a file, a GIF, a trip. Composer with reply, edit (↑ on desktop), mentions, Enter to send
  (Shift+Enter newline on desktop; a send button on phones). What is written, its picture included, waits by channel
  in memory (the last 20 written to) until sent or signed out; a message that didn't go comes back to it,
  one written offline says it goes once you are back. Opening a channel on a desktop puts the focus in the composer,
  unless the address names a message or push-to-talk is on (V is its key); a community opening on its last channel has it
  on its heading, and on a touch screen it would open the keyboard.
  An `@` suggests the people who see the channel but you, eight at most, over the composer: by the start of their name or
  of a word in it, accents aside; ↑ ↓, Enter or Tab, a click or a tap pick, Escape closes. It writes their handle
  (`@AnaK` for "Ana K."; see Mentions), and to screen readers the composer is a combobox meanwhile. Only the names of
  people who see the channel show as mentions; a message that mentions you, by name, with everyone or by a reply, has a
  tint and a bar at its left. None of it in a private conversation, where a mention is text.
- **A person's card** — opens over the page, in a sheet on phones, from the member list, an author's name or picture, and
  a mention of one member: picture, name, role in the community, and what to do (write to a friend, ask to be friends,
  block). Yours and a deleted account's don't open; a name several members have leads nowhere.
- **Voice channel** — one tap on it in the channel list joins, the page open staying open, as Discord's: the browser's
  microphone prompt follows a user gesture. Once in it, it stands out in the list and a tap opens its page: the people in
  the middle, larger up to four, a green halo while each talks (in the channel list too, for every member), mute,
  deafen, push-to-talk and leave; or Join, for who came by its link, in the room those take, so nothing moves.
  Screen readers hear who joins, leaves and starts talking, politely and at most every 10 s a person.
  Someone sharing their screen shows a Watch button; the screen sits over the people, with full screen and a way to stop
  watching. Leaving the page stops watching.
- **Inviting** — "Invite people", for those who may, in the community's header and in the empty channel of one with nobody
  else yet: a link ready to copy, one of theirs that lasts a day more at least, else a new one for a week, for anyone;
  other limits are in the settings. Opened signed out, a link says which community it leads to before the sign-in; to a
  member, that they are in it already, with the way there.
- **Community settings** — under a top bar with the way back to the community and "Invite people", a side menu (a picker
  on phones; `?tab=` in the address): General (the name, deleting or leaving), Channels (text and voice, each with its
  Add; reorder, and a menu to rename, delete or say who is in a private one), Members (admins, members, the banned),
  Invites (the links, a new one with its limits). A member who isn't an admin has the name and leaving alone.
- **Admin pages** — People, with the invites, and the audit log, in the same side menu.
- **Microphone** — on the account page and from the call's controls: the microphone this device's calls use (kept in
  localStorage; a call under way takes it without leaving) and a test of it, a level meter that says "We hear you" from
  what the server takes as talking, and hearing yourself. The switch of the app's sounds is there too.
- **Me** — profile, theme (light, dark or the device's), notifications on this device (what pushes is set from each
  community's and channel's bell), sessions, passkeys, language, delete account. Shared with kipitfit where kipitidy has
  the pieces. The theme is kept on the device, and set before the first paint by the one inline script of `index.html`,
  which the CSP allows by its hash. The home page of the signed out follows the device's.

## Features in v1, and what waits

### Communities and channels
- Anyone signed in creates a community and becomes its owner. Roles: owner, admin, member. Admins manage channels,
  invites and members (kick, ban); only the owner deletes the community or hands ownership on.
- Joining is by invite link (`/i/{code}`): optional expiry and use limit, revocable. A banned account can't rejoin.
- Channels are `text` or `voice`, ordered, seen by every member but the private ones.
- **Private channels (decided with #67):** seen by the owner and the admins, always (they manage the community and could
  add themselves), and by the members an admin adds. Made private from the start: none turns public later, which would
  show its past to everyone. To anyone else, an instance admin included, it is `not_found`, and nothing they read, hear
  or are pushed names it. Taken out of it, or no longer an admin, someone is out at once, their call too.
  What they saved just before stands, and the others are told of it. An admin who was also added stays in once demoted:
  who is in the channel, in the settings, lists them and says so.
- **Known and accepted for now:** whoever inherits a community, its owner's account gone, sees its private channels and
  their past as any owner does. `screens_full`, the limit being the whole server's, can hint that a screen is shared
  somewhere the person isn't.

### Messages
- Send, edit (author), delete (author, or an admin), reply to a message. Body up to 4000 characters.
- A small markdown subset rendered by our own parser: bold, italic, strikethrough, inline code, code blocks, links,
  mentions (`@user`, `@everyone` for admins). No HTML, ever.
- Unread state per channel (last read message id), mention counts on the channel, the community icon and the tab's
  title; a channel in a visible tab is read up to its newest message once the end of the list shows, on every tab and
  device of yours. Scrolled up, what comes stays unread, though not pushed, and a button leads back to the newest.
- History loads 50 at a time going up; the client keeps at most 200 per channel in memory (see Memory budgets).
- Typing indicators.

### Voice
- Join one voice channel at a time; mute, deafen, who is talking. Deafened, you show as muted too, and unmuting hears
  again.
- A call says what it waits for: the microphone's permission, the connection, or who it calls. The bar also says when
  push-to-talk is on, and while it lets you be heard.
- Push-to-talk: hold V on a desktop while the tab has focus (a browser can't take keys from other apps), or hold the
  button on a phone.
- Up to 25 people per voice channel in v1.
- A call says it reconnects as soon as its connection, the socket or the network is down, and joins again by itself.
- Share a screen or a window, for those of the call who choose to watch.

### Sounds
- You hear yourself join, leave, mute, unmute, deafen and undeafen, the connection lost, the call ending on you, and it
  ringing at who you call; the others joining and leaving your call, unless deafened, once for several; a private
  message or a mention. Coming back after a drop is silent, and so is who was there already.
- A message sounds where a push would come of it, by the same levels: not while a visible tab shows its channel, at
  most every 2 s, in one tab of the browser (Web Locks, so with https only, as voice and push), and never on a
  browser that gets the push.
- Made with Web Audio on one context (`web/src/lib/sounds.ts`), no file. One that can't play at once is dropped, never
  played late: before the page is touched, or a message over 30 s old when a tab wakes up.
- One switch a device (localStorage) turns them off, but for an incoming call, which always rings.

### Friends
- Friends are kipitid's, the same in every app: kipitchat copies them and sends it what you do. A server never
  connected to kipitid has none, and an account never linked to it has none (`friend_not_linked`). Once kipitchat left
  kipitid (`leave-kipitid`, README), they are its own, or private conversations would close.
- `/friends` has your requests and friends, your link (`/friends/<your id>`) and a field for someone else's. A member
  of a community opens it too.

### Blocks
- You block anyone from their page (`/friends/<id>`, which the members of your communities link to), and unblock them
  there, from the list on `/friends` (on the account page without friends) or from your conversation. They aren't told:
  what they try is refused in the words for someone who isn't a friend, and a friend request of theirs waits, seen by
  them alone.
- Between the two, the friendship ends, so neither writes nor calls; what was said stays readable to both.
- A community is shared, so both stay in it and go on. For you only, their messages are folded, each opened by a tap,
  don't mark anything unread, mention you or push, and aren't read out; a reply to them hides what it quotes.
  Unblocked, what they wrote is unread again, but a mention made meanwhile isn't given back.
- Voice channels don't change, nor what admins see and do.
- Pictures come from kipitid, which has the files: kipitchat keeps only their version and passes them on.

### Private messages
- Two friends write to each other in a conversation, a text channel of no community: replies, edits, GIFs, typing and
  unreads as anywhere. It is made when one of them opens it, one per pair, and shows to the other once something is
  written. Every message counts and pushes as a mention would; the conversation's bell can silence it. On a
  server never connected to kipitid there are no friends, so none of it.
- Friends no more, both still read it and delete their own messages, and neither writes, edits or shows as typing
  (`not_friends`).
- They call each other from it, too: the call rings the other's open tabs and pushes to their devices, until they
  answer, decline, or 45 s pass. Either leaves when they like; the one left can be joined again, without ringing.
- A call that rang and ended with no word from the other (the caller hung up or lost their connection, or 45 s passed)
  leaves a "Missed call" line in the conversation, as a message of the caller's: it counts as unread, pushes and sounds as
  one, and can be replied to, reacted to and deleted, not edited. One line for each time it rang. Declined, answered on
  any device, or ended by the two parting, it leaves none.

### Push
- Mentions (`@name`, `@everyone` from an admin or the owner, a reply to you) push to your devices by default; the
  bell of a community or a channel sets what pushes from it: every message, mentions, or nothing (a channel follows
  its community until given its own level). In your language, never your own messages, nor while a tab of yours shows
  the channel. A push says who wrote where and the start of the message (encrypted to the browser, RFC 8291); the
  next one from the channel replaces it. Turned on per browser from the account page, which asks the browser's
  permission only then, and subscribes the browser again each time the app loads, bound to the session it is signed
  in with. Uses kipitfit's Web Push code (VAPID keys made on first use, kept in `settings`, the private one sealed
  with `KIPITCHAT_SECRET_KEY` when set).

### GIFs
- "Send a GIF" in the composer's + menu opens a picker: trending GIFs, or those matching what is typed once typing pauses
  (300 ms), 24 at a time; arrows go through them, Enter or a tap sends one at once (replying if replying). A message
  shows it at its aspect ratio, 300 px at most. With `prefers-reduced-motion`, GIFs show their first frame, playing
  while hovered or from a tap (the picker's while hovered or focused).
- **Provider: KLIPY** (docs.klipy.com), checked in December 2026. Tenor's API took no new clients from January 2026
  and was shut down on 30 June 2026. GIPHY is alive, but its API rules forbid proxying API calls and media ("All
  requests to GIPHY should be made directly from the client side"), caching, and changing its media URLs; it wants
  client-side analytics pings, and a production key is paid, its price negotiated. KLIPY is free at production
  (unlimited requests; a test key allows 100 an hour), its ads and analytics are optional and off by default, its
  attribution light: "Search KLIPY" as the search's placeholder is required, "Powered by KLIPY" optional (both shown).
  Its terms forbid server-side requests, proxying and caching unless KLIPY approves them in writing
  (developers@klipy.com): the hoster asks before turning GIFs on for real use. Its licence isn't sublicensable, so
  each instance uses its own key.
- **KLIPY's other rules** (docs.klipy.com/integration-requirements.md): results show as KLIPY sends them, in its
  order and composition, never filtered (rule 4), and nothing interferes with its ranking, measurement or
  monetization (rule 6). The server passes every search result on as it comes. **Ads:** KLIPY ads are an HTML
  string to render in a WebView, delivered only to mobile user agents and only for requests that carry a
  `customer_id` and the `ad-*` sizes; kipitchat sends none of them (and couldn't render ad HTML under its CSP), and
  ads are off for a key until turned on in KLIPY's Partner Panel, so none come. **The approval request** names what
  to clear with KLIPY: server-side search and media proxying; the browser keeping a file an hour (`private,
  max-age=3600`, then asked again) and the server keeping the media URLs of the GIFs last served in memory (see
  below), no file stored on the server; no ads; results shown unfiltered.
- **Privacy:** browsers never reach KLIPY. The server searches (`GET /api/gifs`) and streams each GIF's files
  (`GET /api/gifs/{slug}/{file}`), so KLIPY sees the instance's address only, never a viewer's; the CSP keeps
  `img-src 'self' data: blob:` (blob: is a picture before it is sent). Both are under `/api`, which the service worker never caches; files are kept by the
  browser an hour (`private, max-age=3600`), then asked again: KLIPY's terms forbid retained copies.
- **Only KLIPY's GIFs:** a message stores the GIF's KLIPY slug, size and title in `messages.gif`, found by the server
  from the slug the sender picked (`items?slugs=`); a client never gives a URL nor a size. KLIPY's media URLs can't be
  derived from a slug, so the server keeps, for the 1024 GIFs used last (an LRU fed by searches and lookups), the URLs
  of the four files it serves and nothing else, about 0.5 MB full (`TestCacheMemory`), and asks KLIPY again for one
  it forgot, once however many want it at the same time; a slug KLIPY hasn't isn't asked about again for a minute. It asks KLIPY for webp, jpg and gif files only (`format_filter`), so answers carry no mp4 nor webm.
- **The media proxy** (`infrastructure/klipy`) fetches only https URLs on KLIPY's media hosts (`static*.klipy.com`),
  redirects included (3 at most, on those hosts or the API's), so it can't be pointed elsewhere (SSRF); only
  `image/webp`, `image/gif` and `image/jpeg` come back, from kipitchat's origin with `sandbox` CSP and `nosniff`; a
  file over 8 MB is refused, or cut at 8 MB when it doesn't say its length; 10 s for headers, a minute for a file.
  It streams (a 32 KB buffer), never holding a file in memory, 32 files at once in all (past them `503 gifs_busy`), on
  32 kept connections. Signed-in people only, 30 searches and 600 files a
  minute each. The key is in KLIPY's URL path: errors never carry the URL. `KIPITCHAT_GIF_API_KEY` turns it on;
  without it the button is hidden and the routes answer `gifs_off`. KLIPY failing (down, refusing the key) answers
  `503 gifs_unavailable` and is logged as a warning once a minute at most, never as an error per request. Tests run on fake KLIPYs
  (`KIPITCHAT_GIF_API_URL`, whose own host is then the only media host).

### Pictures (decided with #57)
A message holds one picture, or one other file (see Files), with a text or without; not both, nor several.

- **What is taken:** JPEG, PNG, WebP and GIF, told apart by the file's bytes, never by its name nor the client's word;
  SVG is a page, not a picture, and is refused. 10 MB, 50 megapixels and 12 000 pixels a side at most, 30 pictures per
  10 minutes a person besides the messages' limits. The web app makes a photo (JPEG) over 2560 px a side smaller first.
- **One request:** `POST /api/channels/{id}/pictures`, a form of the message's JSON then the file. The server checks who
  sends, the text and the limits, then streams the file to the disk: no upload to abandon, and the same nonce again gives
  the same message without storing the file twice.
- **Metadata:** the server copies the parts of the file that draw the picture and no other (`infrastructure/pictures`),
  whatever the client did. EXIF (its GPS position too), XMP, IPTC, comments, texts, embedded previews, unknown parts and
  what follows the picture's end (a phone's motion photo) never reach the disk. Kept: the colour profile, a GIF's or
  PNG's animation, and a JPEG's orientation, written anew alone. Nothing is decoded, so the pixels are the sender's
  and what they show, or hide in them, is theirs: a visible street sign, a watermark.
- **Files:** `pictures/<message id>` in the data directory, read by the message's channel alone
  (`GET /api/channels/{id}/pictures/{msg}`), with `nosniff` and a `sandbox` CSP. The browser keeps one but asks
  each time (an `ETag`), so a picture deleted, or whose reader left, shows no more.
- **S3, optional (#65):** with `KIPITCHAT_S3_ENDPOINT`, a file is made in the data directory as above, then moved to
  `pictures/<message id>` in the bucket before its message is saved. The bucket is private: the server streams a picture
  from it after the same checks, never an address in it. A file still in the data directory, from before S3, is served
  from there; nothing moves it. `minio-go` signs the requests, as in kipitid and kipitfit.
- **Going:** a message emptied or deleted, by any path (its channel, its community, its author's account here or at
  kipitid), has its file noted in `loose_pictures` by the database's own triggers, and removed within a minute; it can't
  be fetched from the moment the message goes. A file being sent is noted there first, due in an hour, until its message
  takes it: one cut midway goes too. Nothing ever lists the directory to delete what it doesn't know, so a wrong or older
  database can't take the pictures with it.

### Files (decided with #68)
A message holds one file of any type, with a text or without. It is sent, kept, moved to S3 and removed as pictures are,
by the same code, under the same name (`pictures/<message id>`) and through the same `loose_pictures`.

- **Never opened in the app:** `GET /api/channels/{id}/files/{msg}` always answers `application/octet-stream` as an
  `attachment`, with `nosniff` and a `sandbox` CSP: a page or an SVG run in the app's origin would act as its reader. So
  no PDF nor video shows in the app. The type isn't kept, since nothing would use it.
- **Name:** its last part only, without control and invisible characters (a right-to-left override hides an `.exe`) nor
  those Windows refuses, 200 bytes at most (`domain.FileName`). It is only ever shown and sent back: on the disk, the
  file has its message's id.
- **As it is:** unlike a picture's, its metadata stays: a file is sent to be had whole. A picture sent by the file
  button, too.
- **Limits:** `KIPITCHAT_MAX_FILE_MB`, 25 by default, 0 for no files, 1024 at most; 30 pictures and files per 10 minutes
  a person; 45 minutes to come. The app knows the limit (`max_file` in `/api/auth/state`) and says so before sending.
- **A full disk** stops the database too, so files stop first: the free space is read before a file and every megabyte
  of it, and under 256 MB it is refused (`disk_full`) and what was written goes. Pictures too, and with S3 as well,
  since both are made on the disk.
- **Memory:** streamed both ways, 32 KB at a time; to S3 in one request, as an upload in parts cut short stays in the
  bucket unseen.

### Link previews (decided with #69)
The first web link of a message, as the app's markdown finds it, gets the title, text and picture of its page under it.
Off unless the hoster sets `KIPITCHAT_LINK_PREVIEWS`: the server opens addresses anyone can write.

- **After the message:** sending never waits. A worker reads the page, saves what it says and tells the channel with
  `message.preview`. 4 pages at once and 64 waiting, everyone's together, 10 a minute a person; past that, a page that
  fails or one without a title, there is no preview and nothing says so.
- **Where it may go** (`infrastructure/linkpreview`): the address is checked as each socket connects, after the name is
  looked up, so a redirect or a DNS answer that changes meets the same check. Public addresses only: no private,
  loopback, link-local (a cloud's metadata), shared, reserved nor documentation range, nor an IPv6 address standing for
  an IPv4 one (mapped, NAT64, 6to4, Teredo); none of the server's own, on its interfaces or `KIPITCHAT_PUBLIC_IP`. Ports
  80 and 443, no user in the URL, 3 redirects at most, no cookie, no referrer, and no proxy from the environment, which
  would connect in the check's place.
- **What is read:** 1 MB of an HTML page, tag by tag up to the end of its head (`golang.org/x/net/html`'s tokenizer),
  nothing run; Open Graph's tags, then Twitter's, then the title and description. 5 s, and 5 s for the picture. UTF-8 and
  Western pages only.
- **The picture,** 2 MB and 16 megapixels at most, is kept by the message pictures' code: its type read from its bytes,
  no SVG, no metadata. The server serves it, so a site never learns who reads.
- **Its words are the page's,** so a preview always shows the host that answered, and nothing in it is markup.
- **Going:** the sender removes it for everyone, and an edit that keeps the link doesn't bring it back; another link
  does. It goes with its message by a trigger, and after 30 days, its picture through `loose_pictures`.
- **Known costs:** links in private channels and conversations are opened too, so one meant to be opened once may be
  used up; the site sees the server's address and that someone shared the link.

### Trips of kipitogether

- A link to a trip, to a hike of its plan (`/trips/{id}/plan?hike={event}`) or to a poll (`/trips/{id}/polls/{poll}`), shows as a card under the message. The +
  menu sends one: a message that is that link and nothing else, shown as its card alone.
- **A card is asked for as its reader** (`infrastructure/apps`, kipitogether's `/api/world/v1/trips`, with a kipitid pass), and
  never kept in the message nor sent by the socket, unlike a link preview: a channel has people who aren't in the trip.
  They get a 404, and "A private trip". The link's text says "A trip", not its name, so a push or a quote doesn't either.
- The link must start with the address kipitid gives for kipitogether. The server never opens the link itself.
- A plan that changed shows once the message is looked at again, a minute later at the earliest: nothing is pushed.
- **A poll is answered in its card**, with a pass to write asked only then. The answer shows at once, and the counts of an
  open poll are asked again every 30 seconds while its page is looked at. Who said what, asking and closing stay in
  kipitogether. When kipitid lets kipitchat only see, the card has no buttons and says to open it.
- **A photo goes in a trip's album only when its box is ticked**, for each photo: the album shows its time and place, which the
  message's copy has lost. It goes after the message, from the file picked, straight to kipitdocs, whose albums they are:
  passing it through kipitogether would need a pass for a pass. kipitogether says which space the trip is and whether
  the person may add to it. The message doesn't say it is in an album: others in the channel may not be in the trip.
- Without kipitogether, or an account there, a link is a link.

### Shared screens (decided with #70)
Someone in a call, in a voice channel or between two friends, shares a screen or a window; the others see that they do
and choose to watch.

- **Beside the voices, not with them:** a screen shared, and one watched, is a peer connection of its own on the same
  port, offered once (`infrastructure/sfu/screen.go`). Voice's connections, memory and negotiation don't change, a screen that
  fails leaves the call as it is, and over TCP a late video packet doesn't hold the voices back.
- **VP8 only,** the codec every browser sends and takes, forwarded as it came, never decoded. The app asks for 1920×1080
  and 15 frames a second at most, text kept sharp before moves smooth. No sound of the screen.
- **Limits:** `KIPITCHAT_MAX_SCREENS` at once on the whole server (4; 0 turns sharing off, and the button goes), as it
  is the hoster's upload they guard: 24 watchers of a 2.5 Mbit/s screen take 60. `KIPITCHAT_SCREEN_KBPS` (2500) goes to
  the browser in the offer (`b=AS`, `b=TIAS`), and past one and a half times that, over 4 s, the server drops the packets. A
  person shares one and watches one, 20 starts a minute.
- **On a poor link, voice first.** *The sharer's:* the server reports when each packet came (transport-cc), and the browser
  lowers the picture to what the link takes. *A watcher's:* one picture goes to all, so it can't be lowered for one; when
  a browser reports a tenth of its packets lost for 2 s, it stops watching (`screen_slow`) and the call goes on. What was
  lost is sent again from one copy a screen keeps of its last 512 packets, up to a tenth of what a watcher gets: without
  that cap, packets sent again took a full link whole.
- **A watcher starts from a whole picture,** asked of the sharer's browser when they connect and when theirs says it
  needs one, once a second at most.
- **It ends at once** with its call, however that ends: `voice.Service.drop` is the one way out, and stops both.
- **Phones watch only:** their browsers can't share a screen. An iPhone's full screen is the video's own.
- **Known costs:** the sharer's browser sends its screen even when no one watches. On a link with a long queue, a watcher's
  voices may lag for a few seconds until the watching ends.

### Search
- **What:** the messages of the community or the private conversation you are in, by the button in a channel's top bar;
  newest first, 25 at a time. Every word has to be there, whatever its case and accents; the last one may be only begun
  (from two characters). No operators: whatever is typed is words. GIFs, pictures and files without text aren't found, nor files by their name.
- **Opening one** goes to `?m=<id>` on its channel, which starts at that message instead of the newest and has a button
  back to them; a message deleted since says so. Someone blocked is folded in the results as in the channel.
- **The index** is an FTS5 table without the text (`messages_fts`, `content=''`), kept by triggers on `messages`, so that
  no way of writing, emptying or deleting one can forget it. Its rowids are `messages.seq`, not SQLite's own, which a
  `VACUUM INTO` (the backup) may renumber. `secure-delete` is on: a deleted message's words leave the file at once, not
  when segments merge, so no later backup has them.
- **Who may read** is checked in the search's own query, by the membership at that moment.
- **Cost**, on 200 000 messages of 15 words (a laptop, 2026-12): the migration takes 2.7 s and adds 19 MB to 44 MB; a
  search 0.3 to 60 ms, the slow end being a common word begun, or one asked for in a small community of a big server;
  deleting a message about 0.25 ms, so deleting a channel or an account of 200 000 at once holds the server 50 s.

### Reactions (decided with #61)
- **Six emoji**, 👍 ❤️ 😂 😮 😢 🎉, from a row atop a message's menu, or by a tap on one the message has. No other: a picker
  would need a list of emoji and their names in the app. One of each per person and message, 100 a message in all, since
  each comes with the message and who made it; 20 changes per 10 s a person, taking back included.
- **Who may:** whoever may write in the channel. Friends no more, each still takes theirs back, as they delete their messages.
- **Quiet:** they mark nothing unread, mention no one, push nothing and aren't read out as they come.
- **Live:** `message.react` says what changed, not the new total, so frames in any order add up, and one told twice
  changes nothing.
- **Going:** with their message, however it goes (a trigger for one deleted, whose row stays; a cascade otherwise), and
  with their author's account. Leaving a community keeps them, as it keeps messages.
- **Blocks:** in a community, the app leaves out those of the people you blocked, counts included, as it folds their messages.

### Later, not in v1
- Group conversations, and private messages to people who aren't friends.
- Several pictures or files a message, a PDF or a video shown in the app, a bar for an upload's progress, a still
  first frame of an uploaded GIF for reduced motion.
- Per-person volume on your side (iOS Safari can't set an audio element's volume). Video in voice, and the sound of a shared screen; per-channel permissions, and a channel turned private or public; other emoji to react with; threads;
  a preview for each link of a message; custom emoji; bots and webhooks; end-to-end encryption; federation.

## Architecture

Same layers and rules as kipitfit (see `AGENTS.md`): dependencies point inward, enforced by depguard. Entities and
ports in `internal/domain`, the logic in `internal/usecase/<area>`, adapters in `internal/infrastructure`, handlers
in `internal/delivery/http`; `cmd/kipitchat` wires them.

```
cmd/kipitchat/       main.go: config, open db, wire, serve (HTTP and the voice port)
internal/
  config/            env → Config (KIPITCHAT_*)
  ids/               ULIDs
  domain/            entities, ports, coded errors, permission rules
  usecase/           auth, communities, channels, messages (with reads), directs, voice, push, exports
  infrastructure/
    sqlite/          bun models and repositories; WAL, 1 conn, goose, pre-migrate snapshot
      migrations/
    webpush/         Web Push sender, as kipitfit
    sfu/             pion/webrtc: peer connections, track forwarding, the UDP/TCP muxes
  delivery/
    http/            net/http ServeMux, JSON, auth middleware
    ws/              the WebSocket: auth, the hub, events in and out
web/                 React app, go:embed web/dist
  src/features/      layout, communities, channels, messages, directs, friends, voice, me, auth, invites
  src/lib/           API client, socket client, markdown parser, unread store
```

- **The hub** (`delivery/ws`) lives in memory: it knows which connections belong to which user. A handler that changed
  something (`messages.Send`) publishes the event to a room, by its id: the channel for what happens in one, or the
  community; the hub reads its people from the store at each event (`communities.Audience`), so someone kicked, banned or gone stops getting events at once, with no
  membership cache to fall behind. One replica, so no broker; the published voice port and the SQLite file force one
  replica anyway.
- **Reconnects don't replay.** The socket sends `hello` after every connect; the client then refetches the open
  channel and the unread counts over HTTP. Simpler than an event log, and a dropped socket loses nothing that is
  stored.
- **Voice is an SFU, not a mesh.** Each person sends one Opus stream up; the server forwards it to the others
  without decoding (no transcoding, little CPU). The voice use case owns the rules (who may join, the 25 cap, mute
  state); `infrastructure/sfu` owns pion behind a domain port, so use-case tests run on a fake. The server always
  offers, waiting for its own candidates first (it never trickles); the client answers and trickles. No interceptors
  (no NACK, reports or congestion control for audio), Opus only, with the audio-level header extension. Shared screens
  go the same way on connections of their own (see Shared screens).
- **Voice networking.** All voice traffic goes through one UDP port (ICE UDP mux, `KIPITCHAT_VOICE_PORT`, default
  7881) with ICE over TCP on the same port number as a fallback for networks that block UDP. The server announces
  `KIPITCHAT_PUBLIC_IP` as its candidate (it runs in a container behind the host). The server has a public address,
  so clients behind NAT reach it without TURN; TURN waits until a real network needs it. IPv4 only, no mDNS.
  With no STUN nor TURN, a browser must reach the public IP on 7881 directly, by UDP or TCP: networks that let only web
  ports (80, 443) out, or only through a web proxy, can't join voice, and IPv6-only ones need NAT64 (phone networks have
  it). A network change (wifi to cellular) drops the ICE path; the client joins again by itself (below).

### Stack
- Go 1.26, `net/http` ServeMux patterns, `log/slog`; `github.com/coder/websocket` for the socket;
  `github.com/pion/webrtc/v4` for voice.
- SQLite via `modernc.org/sqlite` (no CGO), bun queries, goose migrations. The website's demo, the server built for the
  browser, takes `github.com/ncruces/go-sqlite3` instead (`driver_js.go`): modernc's doesn't build there. Its page opens
  the socket through a stand-in (`web/src/demo/socket.ts`, `accept_js.go`) to the same hub, and it has no SFU.
- Accounts, sessions, invites, passkeys, mail: `kipitid/accounts` (see Shared accounts); kipitid sign-in:
  `kipitid/client`; friends: `kipitid/social`, its UI `@kipit-labs/social`.
- Web Push from kipitfit (RFC 8291 + VAPID, stdlib).
- React 19 + Vite + TypeScript, Tailwind v4, `@kipit-labs/kipitidy` imported per file, TanStack Query for HTTP data,
  react-router, a virtualized message list (`@tanstack/react-virtual`).
- react-i18next with `en.json` + `fr.json`; API and socket errors carry a `code`; tests fail on a missing key.
- PWA: manifest and icons, a hand-written service worker as kipitfit's (`web/public/sw.js`, registered on load): pages
  from the network first, else the last `index.html` (the app shell: nothing of an account in it, kept with its
  security headers), also when the network answers a server error or takes over 4 s, as during a deploy; the home
  page, which `/` is to the signed out, is never kept (the worker keeps only a page with the app's root, and installs
  from `/login`); the hashed `/assets` from the cache, every file a new `index.html` doesn't name dropped once it
  lands, so no tab sticks to an old version; `/api` never cached: an old message list would look live. Offline, a
  banner says what shows may be out of date, the app opened with no signal says it starts when the connection is back,
  and the socket reconnects as soon as it is. The same worker shows the pushes. An install card on Home: Chrome's and
  Android's install prompt, or Safari's Share steps on iPhone and iPad; dismissed, it stays hidden on that device.
- Image `ghcr.io/kipit-labs/kipitchat`, one replica: a new version stops the old container before it starts.
- **HTTP** may come through a proxy or a tunnel. **Voice** can't take a tunnel that carries only HTTP: port 7881, UDP and
  TCP, is published on a host with a public IP, which `KIPITCHAT_PUBLIC_IP` names.
- **Data:** back up `/data` with `VACUUM INTO` a copy of the database (consistent while the app writes); restoring is
  putting the copy back as `/data/kipitchat.db` before the app starts.
  **The pictures and files people send are beside the database** (`/data/pictures`), which `VACUUM INTO` doesn't hold, nor the snapshot
  taken before a migration: a backup must copy that directory too, after the database, so every picture the copy names is
  in it (but for those deleted in between). Files never change once written: copying the new ones is enough. A message
  restored without its file says the picture is unavailable; a file restored without its message stays unread on the disk. With S3 (see Pictures), the bucket holds them instead.

## Shared accounts

kipitid, kipitfit, kipitrek and kipitchat run the same account logic, from the `accounts` module in the kipitid repo
(kipitid#74): kipitid's own account rules, the most complete copy (setup token, invites, registration, sessions,
resets, email verification, bans, passkeys, second factors, audit), generic over each app's user type, with
`accountstest` (the contract every storage adapter passes), `accountshttp` (the routes, cookie and limiter) and
`@kipit-labs/accounts` (the pages). Its passkey, mail and password adapters come with it. An app keeps only its SQL, migrations, its own user columns and wiring.

Order (kipitid#74): kipitid's server moves onto the module first, its tests unchanged; then provider sign-in and
linking, `accountshttp`, the UI package; then kipitfit, kipitrek (which converges on the same behaviour: setup token,
invites table) and kipitchat.

## Data model

SQLite STRICT tables, TEXT ULID ids (message ids order messages), UTC TEXT times.

| Table | Key columns | Notes |
|---|---|---|
| `users`, `sessions`, `invites`, `passkeys`, `password_resets`, `settings` | as kipitfit | `invites` are the instance's sign-up invites, not a community's; `settings` holds the VAPID keys, where kipitid's sync is (`kipitid_cursor`) and the kipitid left (`kipitid_left`); `users.picture` is the version of the picture at kipitid, `''` for none; `users.avatar_id` is the id there, which the avatar is drawn from, `''` for an account that isn't kipitid's |
| `push_subscriptions` | user_id, session_id, name, endpoint (unique), p256dh, auth | a browser of yours that gets pushes while the session it subscribed with is live (not expired, used in the last 7 days, and signed in at the provider when local sign-in is off: what the accounts module takes); the app subscribes it again on each load, so a new sign-in takes it over; 10 per person, subscribing one more drops the oldest; a 404, 410 or 403 (subscribed with other keys) from its push service deletes it |
| `communities` | name, owner_id | the owner's account deletion passes it on (see Rules of the domain); the icon comes with pictures |
| `members` | community_id, user_id, role (owner\|admin\|member), joined_at, notify (all\|mentions\|none) | primary key (community_id, user_id); notify is the member's level for the community, default mentions; a nick comes when something shows one |
| `friendships` | user_a, user_b, requested_by, accepted_at | kipitid's, one row per pair, the lower id first; only its sync writes them, or kipitchat once it left kipitid; kept when someone leaves kipitchat, gone with the person |
| `blocks` | blocker_id, blocked_id, created_at | one way; kipitid's when both are linked to it, else kipitchat's own; kept when someone leaves kipitchat, gone with either person |
| `bans` | community_id, user_id, banned_by, reason | |
| `community_invites` | code, community_id, created_by, max_uses, uses, expires_at, revoked_at | the link is the credential; revoked for good when its maker stops being an admin |
| `channels` | community_id (NULL for a private conversation), kind (text\|voice), name, position, private | |
| `channel_people` | channel_id, community_id, user_id | the members added to a private channel; a foreign key to `members`, so whoever leaves the community leaves them; its owner and admins are in without a row, and one who has one stays in without their role |
| `directs` | channel_id, user_a, user_b | the two people of a conversation, the lower id first, one per pair; kept when someone leaves kipitchat; a deleted account leaves its side NULL, and the conversation goes with the second |
| `channel_members` (view) | channel_id, user_id, role, notify, joined_at | who is in a channel: its community's members, only the owner, the admins and `channel_people` for a private one, or the two of a conversation (role `member`, notify `all`); always asked for one channel or one person, as anything else reads every membership |
| `messages` | channel_id, author_id, nonce, body, gif, picture, file, missed_call, reply_to, created_at, edited_at, deleted_at, seq | id a server ULID; unique (author_id, channel_id, nonce), the sender's idempotency key in the channel: across them, it told whether another still exists; gif the KLIPY GIF as JSON `{slug, width, height, title}` (body `''`), found by the server; picture the picture as JSON `{type, width, height}`, read from its file by the server, which is under the message's id; file another file as JSON `{name, size}`, there too; missed_call 1 for a call of its author's the other person of the conversation missed (body `''`); a delete keeps the row with an empty body, no gif, no picture, no file and no missed call, so replies still point somewhere; author_id NULL once the account is deleted, a foreign key with no cascade (see Rules of the domain); goes with its channel |
| `previews` | message_id, preview, picture_id, due_at | a message's link preview as JSON `{url, site, title, text, picture, picture_id}`, until due_at; its picture's file is under picture_id; goes with its message, by a trigger when that is only emptied (see Link previews) |
| `loose_pictures` | id, due_at | pictures and files to remove from due_at on: written by triggers on `messages`, and before one is stored until its message is (see Pictures) |
| `messages_fts` | rowid (`messages.seq`), body | the search index, without the text; written by triggers on `messages` (see Search) |
| `reactions` | message_id, user_id, emoji, created_at | primary key (message_id, user_id, emoji); goes with its message, deleted by a trigger when that is only emptied; no cascade from the user (see Reactions) |
| `mentions` | user_id, channel_id, message_id | written on send and edit, from the parsed body, for members only; an edit or a delete takes its rows back; channel_id (the message's) makes each channel's count one index range; goes with its message |
| `read_states` | user_id, channel_id, last_read_id | only moves forward; your own message, but a missed call, reads the channel up to it; unread = someone else's message after last_read_id; none = never read; goes with its channel |
| `notify_prefs` | user_id, channel_id, level (all\|mentions\|none) | a channel's own level; no row follows the community's (`members.notify`); goes with its channel |

Voice state (who is in which channel, mute) stays in memory: it means nothing after a restart.

## HTTP API and socket

JSON, session cookie, as kipitfit.

| Method | Path | Does |
|---|---|---|
| GET POST | `/api/communities` | yours; create one |
| GET PATCH DELETE | `/api/communities/{id}` | with the channels you are in; owner deletes |
| GET DELETE | `/api/communities/{id}/members[/{user}]` | list; kick (admin) or leave (yourself) |
| PATCH | `/api/communities/{id}/members/{user}` | `{role}`: admin, to someone below your own role and never above your own role; the owner giving `owner` hands it on |
| GET PUT DELETE | `/api/communities/{id}/bans[/{user}]` | admin |
| GET POST DELETE | `/api/communities/{id}/invites[/{code}]` | admin |
| GET POST | `/api/invites/{code}` | preview (name, member count) signed out, with its id for a member already in it; join |
| POST PATCH DELETE | `/api/channels[/{id}]` | admin; `private` on making one; `PUT /api/communities/{id}/channels/order` reorders |
| GET PUT DELETE | `/api/channels/{id}/members[/{user}]` | those in it list who is; an admin adds a member to a private channel, or takes them out |
| GET PUT DELETE | `/api/social/connections`, `/api/social/people/{id}`, `/api/social/friends/{id}` | signed in: `kipitid/social`'s routes, connections and friends only when connected to kipitid or since leaving it; connected, asking, accepting and unfriending go to kipitid, then pull. Everyone's profile reads as private, or it would differ for someone who blocked you |
| GET | `/api/social/people/{id}/picture` | signed in: the picture, fetched from kipitid |
| GET PUT DELETE | `/api/social/blocks[/{id}]` | signed in: whom you blocked; block, unblock, at kipitid when both are linked to it |
| GET | `/api/directs` | signed in: your private conversations with a message, the latest first, then your friends without one, `[{channel_id, user_id, name, picture?, friends, joined, last_message_id}]` (`channel_id` `""` before the first opening, `user_id` `""` for a deleted account) |
| PUT | `/api/directs/{user}` | signed in: the conversation with a friend, made when there is none; `not_friends` for anyone else, an unknown id included |
| GET | `/api/communities/{id}/voice` | member: who is in its voice channels, those they are in, `[{community_id, channel_id, user_id, name, picture?, muted, deafened, talking, ringing, sharing}]`, by channel then by who came first |
| GET | `/api/directs/voice` | signed in: who is in the calls of your private conversations, the same way (`community_id` `""`, `ringing` for who calls and has no answer yet) |
| GET | `/api/channels/{id}/messages?before=&after=` | member: 50 a page, oldest first; `before` the 50 before that id, `after` the 50 after it, neither the newest; deleted messages left out |
| PUT, DELETE | `/api/channels/{id}/messages/{msg}/reactions/{emoji}` | who may write there, taking theirs back even when they no longer may; `invalid_reaction` for another emoji than the six, `too_many_reactions` past 100 on the message; 20 per 10 s a person |
| GET | `/api/search?in=&q=&before=` | member of the community or conversation `in`: the 25 newest messages with the words of `q`, or the 25 before message `before`; `invalid_search` with no word or over 100 characters; 30 a minute a person |
| GET | `/api/gifs?q=&page=` | signed in: 24 KLIPY GIFs `[{slug, width, height, title}]`, trending for no `q` |
| GET | `/api/gifs/{slug}/{file}` | signed in: a GIF's file (`sm.webp`, `sm.jpg`, `md.webp`, `md.jpg`) streamed from KLIPY |
| POST | `/api/channels/{id}/messages` | member: `{nonce, body, gif?, reply_to?}` (a GIF by slug, with no body); `201`, or `200` with the same message when that nonce was sent there before (a resend after a dropped network); the server makes the id |
| POST | `/api/channels/{id}/pictures` | member: a form of `message`, that JSON with no gif, then `picture`, the file; answers as sending a message does |
| GET | `/api/channels/{id}/pictures/{msg}` | member: the message's picture, from the disk or S3 |
| POST | `/api/channels/{id}/files` | member: the same with `file`, any file with its name, up to `KIPITCHAT_MAX_FILE_MB` |
| GET | `/api/channels/{id}/files/{msg}` | member: the message's file, as an attachment |
| PATCH | `/api/channels/{id}/messages/{msg}` | the author: `{body}`, which may be `""` beside a picture or a file |
| DELETE | `/api/channels/{id}/messages/{msg}` | the author, an admin or the owner |
| GET | `/api/channels/{id}/previews/{msg}` | member: the picture of the message's link preview |
| DELETE | `/api/channels/{id}/messages/{msg}/preview` | the author |
| GET | `/api/unreads` | signed in: yours in every text channel of your communities and conversations (`community_id` `""`, each unread message of theirs a mention), `[{community_id, channel_id, last_read_id, unread, mentions, notify}]`, one query |
| PUT | `/api/channels/{id}/read` | member: `{last_read_id}`, a message of that text channel; never moves back; answers your unread there, and sends it as `read` to your sockets |
| PUT | `/api/channels/{id}/notify` | member: `{level}`, `all`, `mentions`, `none`, or `""` to follow the community; `204` |
| PUT | `/api/communities/{id}/notify` | member: `{level}`, `all`, `mentions` or `none`; `204`; `GET /api/communities/{id}` gives yours as `notify` |
| GET | `/api/push` | signed in: `{public_key, devices}`, the VAPID key to subscribe with and your browsers getting pushes |
| PUT DELETE | `/api/push/subscription` | signed in: the browser's `PushSubscription.toJSON()` and a `name`, bound to the session; delete by `{endpoint}`, only your own |
| GET | `/api/ws` | signed in: the WebSocket, same origin only, signed in by the session cookie |

Socket frames are JSON `{"t": "<type>", "d": {…}}`. Sending messages stays on HTTP, so it has status codes, retries and
the same tests as every other write. Every event of a channel goes to its members online, those in it, read at the event:
the community's, fewer for a private channel, or the two people of a private conversation (`community_id` `""`).

| Frame | Way | Who gets it, or may send it | Data |
|---|---|---|---|
| `hello` | to you | each socket once connected | `{user_id}` |
| `message.new` | to members | those in the channel, the sender's other tabs included | the message |
| `message.edit` | to members | the same | the message |
| `message.delete` | to members | the same | `{id, channel_id, community_id}` |
| `message.react` | to members | the same | `{id, channel_id, community_id, emoji, user_id, name, on}`: a reaction added (on), or taken back |
| `message.preview` | to members | the same | `{id, channel_id, community_id, preview}`: the page of its link, or null once removed |
| `typing` | both | sent by a member in a text channel of theirs, at most once a second per socket; to the others in it | to the server `{channel_id}`; from it `{community_id, channel_id, user_id, name}` |
| `member.remove` | to members, and the one removed | someone kicked, banned or leaving; an account going (`erased`: its messages went too), told to its friends and the people it has a conversation with too, `community_id` `""` | `{community_id, user_id, erased?}` |
| `read` | to you | your sockets, after a read on any of them | your unread in the channel, as `GET /api/unreads` lists it |
| `friends` | to you | your sockets, when a friendship of yours is asked, accepted or gone, or you block or unblock someone, here or in another app: fetch them again. The one blocked gets it only when a friendship or request of theirs ends, as when unfriended | `{}` |
| `channels` | to you | your sockets, when a channel you are in is added, renamed, moved or deleted, you are added to a private one or taken out, or your role changes: fetch your communities' channels again. Who isn't in a private channel gets nothing of it, not even that it moved | `{}` |
| `mention` | to you | your sockets, when a message after your last read mentions you (`on`) or stops to (an edit, a delete) | `{community_id, channel_id, message_id, on}` |
| `focus` | to the server | a socket's tab shows a text channel while visible (`""` for none): no push of that channel to you meanwhile; sent again after a reconnect | `{channel_id}`, at most 64 characters; 10 a second per socket, past that dropped |
| `voice.join` | to the server | a member, for a voice channel of theirs, or one of two friends, for their conversation (calling the other when no one is in it): the socket's call (one per socket; joining another channel moves it) | `{channel_id}` |
| `voice.offer` | to you | the socket in the call: the server's SDP offer, at the join and when someone starts or stops sending | `{sdp}` |
| `voice.answer` | to the server | the socket in the call, answering the last offer | `{sdp}`, up to 32 KiB (with `screen.answer`, the only frames over 4 KiB) |
| `voice.candidate` | to the server | the socket in the call, trickling its ICE candidates; past 32, ignored | `RTCIceCandidate.toJSON()`: `{candidate, sdpMid, sdpMLineIndex, usernameFragment}` |
| `voice.mute` | to the server | the socket in the call, for itself only | `{muted, deafened}` |
| `voice.leave` | to the server | the socket in the call | `{}` |
| `voice.decline` | to the server | one of a conversation's two, called by the other: ends that call if it rings still | `{channel_id}` |
| `voice.end` | to you | the socket whose call ended without its asking, or whose `voice.join` was refused | `{code, params?}`: `not_found` (not a member any more, the channel gone, friends no more), `not_friends`, `voice_declined`, `voice_no_answer`, `voice_moved`, `voice_channel_full`, `voice_ice_failed`, `voice_no_media`, `rate_limited` |
| `voice.state` | to members | those in the channel: someone joined, muted, deafened, started or stopped talking or sharing their screen, or their call was answered | `{community_id, channel_id, user_id, name, muted, deafened, talking, ringing, sharing}` |
| `voice.left` | to members | those in the channel: someone left a voice channel | `{community_id, channel_id, user_id}` |
| `screen.share` | to the server | the socket in a call: shares its screen, in place of the one it shares. `n` is the client's own number for it, which every frame about it carries | `{n}` |
| `screen.watch` | to the server | the socket in a call: watches the screen someone of the same call shares, in place of another | `{n, user_id}` |
| `screen.offer` | to you | that socket: the server's SDP offer for its screen `n`, the only one | `{n, sdp}` |
| `screen.answer` | to the server | that socket | `{n, sdp}`, up to 32 KiB |
| `screen.candidate` | to the server | that socket, as `voice.candidate` | `{n, candidate, …}` |
| `screen.stop` | to the server | that socket: stops sharing, or watching | `{n}` |
| `screen.end` | to you | the socket whose screen `n` ended without its asking, or was refused | `{n, code?, params?}`: none when whoever shared it stopped, else `not_found`, `screens_off`, `screens_full`, `screen_slow`, `screen_failed`, `rate_limited` |
| `error` | to you | a frame the server refused | `{code}`: `invalid_frame`, `not_found`… |

No voice frame names a peer: the socket is the call, so a socket can't answer, mute or leave for another, nor for
another's screen. Voice and screen frames count 50 a second per socket, past that dropped (`voice.leave` and `screen.stop` never are).

Coming: `community.*`. A socket
closes with `4001` when its session ends (signed out, banned, deleted), `1001` when it misses a heartbeat, `1009` on a
frame over 4 KiB (an answer over 32 KiB); one 64 events behind is cut. The client reconnects with backoff (1 s doubling to 30 s, jittered),
except after `4001`, and catches up over HTTP on `hello`.

## Rules of the domain

- **Permissions** are one function in `domain` (`Can(member, action)`), tested as a table; handlers and the hub
  both go through it. A user who isn't a member gets `not_found`, never `forbidden`, so community ids leak nothing.
- **Rate limits** per user: 5 messages per 5 s per channel and 10 across channels, 10 invites joined per hour;
  answer `rate_limited` with `retry_after`. Each limiter (`usecase/limit`) forgets the keys whose window passed once it holds 10 000.
- **Messages:** a body is 1 to 4000 characters once trimmed (`invalid_message`), or none for a GIF or a missed call, which can't be edited; a reply is to a message of the same
  channel that isn't deleted. Only the author edits; the author, an admin or the owner deletes, and the rank is
  checked in the write's own `WHERE` (the person still a member, the role still theirs), so a demotion or a kick
  racing it loses. Deleted, a message keeps its row with an empty body: a reply to it still shows, saying it was
  deleted. A voice channel has no messages (`not_found`).
- **Sockets:** 8 per person (`too_many_sockets`, before the upgrade), frames of at most 4 KiB, 64 events buffered per
  socket: a slow client is dropped, never waited for. A ping every 30 s, which also checks the session; one not
  answered within 30 s closes the socket. A typing frame checks the session too. These checks don't count as using
  the session: an idle one still expires. A ban, a sign-out everywhere or a deletion that comes from kipitid closes
  the person's sockets at once (the sync rechecks those people's sockets once per page of changes), and so does one
  made here (a sign-out everywhere, a session signed out, an account deleted or leaving kipitchat). Events go out one at a time, each to the audience it read, so someone removed
  gets nothing after their own `member.remove`.
- **Messages and gone accounts:** every way an account goes empties its messages in the same transaction: deleting
  your own account, an instance admin deleting it, leaving kipitchat while connected to kipitid (`LeaveUser`, which
  deletes the user and makes them again as kipitid's person), and a deletion at kipitid. Body `''`, author NULL,
  marked deleted: they leave history, and replies say they are gone. A forgotten path fails: the author foreign key
  has no cascade. Linking a local person to their kipitid account (the hand-over) moves their messages to the
  account. The members online of each community they were in get `member.remove` with `erased`, and their pages drop
  the person's messages. The same transaction erases their mentions, reactions, read states, notify levels and push
  subscriptions, and the mentions in their messages: those user columns have no cascade either. The hand-over keeps
  the account's own and drops the local person's.
- **Leaving a community, kicks and bans** take the person out of the community's events at once, and keep their
  messages: what they said stays, under their name. They forget the person's read states, notify levels and
  mentions in that community, in the same transaction: someone who comes back starts afresh. Their push
  subscriptions stay, as they belong to the account, and nothing of that community pushes to them any more.
- **Mentions** come from the parsed body, never from the client's list: the server's parser is a port of the
  client's, both tested on the same cases (`web/src/lib/mention-cases.json`), so code and links mention no one.
  `@name` matches a member's handle, their name without the characters outside letters, digits, marks, `_`, `.` and
  `-` (trailing dots dropped), case aside. A message mentions 20 people at most by name, the first it names; past
  them, names neither count nor push. `@everyone` (any case) mentions every member, uncapped, only from an admin or
  the owner; from anyone else it is plain text, and it is never one person's name: a member whose handle is
  `everyone` can't be mentioned by name. A reply mentions the author of the message replied to. An edit adds and
  takes back mentions, and pushes nothing; a delete takes them back. Link URLs follow one rule on both sides, the
  same regexp rather than each side's URL parser: http or https with a host of letters, digits, marks, `_`, `.` and
  `-` (or an IPv6 address in brackets), no user, a port up to 65535, `%` only as an escape, none of
  `\ < > " { } | ^` and backtick; or mailto. Both read whole characters (code points). The app sends bodies composed
  (NFC); the server compares names and mentions as written (`shortcut`: no Unicode normalization in Go without
  golang.org/x/text, so a name stored decomposed isn't matched).
- **Private conversations** are their two people's: to anyone else, a community's owner or an instance admin, the
  channel is `not_found`, and neither of the two deletes the other's messages. Friendship is read at each write, so an
  unfriending, here or in another app, closes the conversation at once. `@name` and `@everyone` mention no one there.
- **Blocks** are read at each write and each read. Between the two, one block closes the conversation as no friendship
  does (`not_friends`), the call included. In a community they are one way: the unreads, mentions and pushes of the
  one who blocked leave out the other's messages, and the app folds them; the server still sends them, as opening one
  asks for nothing. The one blocked keeps everything as before, and nothing they can read says so.
- **Unreads** never move back, are your own (another's channel or message is `not_found`), and show whatever the
  notify levels: those only choose what pushes.
- **Push** goes out after the message is stored, from a queue of 1024 messages (past it the oldest message's pushes
  are dropped and logged; the message and its unreads stand), sent by 4 workers, each to at most 8 browsers at once,
  10 s per push and a minute per message. Who gets it is read when it is sent, and again every 100 browsers so a
  kick, ban, sign-out or delete midway stops the rest: members of the community, not banned (here or at kipitid),
  not the author, with a live session, whose level asks for it, the message not deleted meanwhile, and no tab of
  theirs showing the channel. A push service failing 5 sends in a row, timeouts included, is skipped for a minute.
  Redirects from a push service are refused. The VAPID subject is `KIPITCHAT_APP_URL` when https; Apple refuses an
  http one, so an http instance (localhost only, as browsers push to secure contexts) gives a placeholder `mailto:`.
  The VAPID private key is sealed with `KIPITCHAT_SECRET_KEY` when set (a plain one is sealed on start); a stored key
  that can't be read is an error logged and no pushes, never new keys made silently. Pushes still queued at
  shutdown are dropped, and none are queued after.
- **Edits** keep no history in v1; `edited_at` shows "(edited)".
- **An owner's account going** (deleted, left kipitchat, deleted at kipitid) passes each community they own to its
  oldest admin, else its oldest member (by `joined_at`), in the deletion's transaction; a community with nobody else
  in it is deleted. An owner banned at kipitid stays the owner: their communities run on under their admins until an
  instance admin override comes.
- **Channels:** who is in one is said once, by the `channel_members` view. Every read of a channel or its messages
  takes who asks and goes through it, and so does every write, in its own `WHERE`: a new path starts from
  `Channel(me, id)`, which finds nothing for someone kept out. The list numbers the channels one sees, as a gap would
  tell. Taken out, someone's unreads, mentions and notify level there are forgotten, as when leaving a community.
- **Voice:** only those in a voice channel join it: anyone else, a text channel or another
  community's id is `not_found`. 25 people a channel (`voice_channel_full`), one call a person (a join elsewhere,
  from any tab, ends the other with `voice_moved`; the same socket joining again moves quietly, and a move refused ends
  the call it was leaving), 10 joins a minute a
  person (`rate_limited`). Each join is a new SFU peer, so what an old one reports is ignored. Joins and drops take
  one lock, so a kick racing a join leaves no call behind.
- **Calls** use the conversation's own channel as the voice channel: its two people only, while friends (`not_friends`;
  parting ends the call, `not_found`). Who joins it empty is `ringing` until the other joins, declines
  (`voice_declined`) or 45 s pass (`voice_no_answer`), kept by the server, so every tab agrees. One that stops ringing
  otherwise than by an answer, a refusal or a parting is missed: the server writes its message, which, unlike one its
  author sends, doesn't mark the conversation read for them, as they may be on another page when it ends. The ring's push
  is sent once, for 45 s at most, to the devices of the one called, unless they silenced the conversation or a tab of
  theirs shows it; the missed call's replaces it.
- **Mute is the server's:** a muted person's packets aren't forwarded, whatever their client does, and a deafened one
  hears nothing and is muted too. Only the person mutes themselves; there is no muting others in v1. The client also
  turns its microphone track off, so a muted browser sends silence.
- **Talking** comes from the audio-level RTP header extension (RFC 6464) the browser writes on each packet: louder
  than -50 dBov is talking, held 500 ms after the last loud packet, sent as `voice.state` on each change. The server
  reads it without decoding, so it costs nothing per listener, and it is the same for everyone; client-side analysis
  would need an AudioContext per stream on every phone. A change goes to the use case from a goroutine of the peer's,
  the latest value only, and the use case tells its events after letting go of its lock: a join or a kick never holds
  up anyone's packets.
- **Voice limits:** audio only on its connections (the server's offers carry one audio m-line, Opus; video can't be answered in, a
  second track is stopped unread), 100 packets and 16 000 bytes (headers included: 128 kbit/s) a second a person,
  past which the second's packets are dropped (the offer asks 64 kbit/s of Opus), and never a padded packet or a
  payload over 1275 bytes, the biggest Opus makes: what a person sends goes out 24 times. 32 ICE candidates a peer; on
  a public `KIPITCHAT_PUBLIC_IP`, a client's private, loopback and link-local candidates are dropped (from the frames
  and the answer), so the server's checks never reach the networks it sits in. A 32 KiB answer, 50 voice frames a
  second a socket. The voice port takes anyone's connections: TCP holds 256 at most, 16 from one address, and closes
  one that hasn't named a peer of the server's in its first STUN within 3 s (pion's default keeps it 30 s, three
  goroutines each).
- **Leaving voice** happens on `voice.leave`, on socket close, when the peer isn't connected 15 s after joining or
  its ICE fails (`voice_ice_failed`: 5 s without a word, then 10 s), and after 30 s without audio
  (`voice_no_media`). Losing access ends the call at once, tracks and subscriptions both, before anything else is
  forwarded: a kick, a ban, leaving the community, taken out of a private channel or no longer an admin, the channel or community deleted (`not_found`), and every way a
  session or account ends (sign-out everywhere, a session signed out, deletion, leaving kipitchat, a kipitid ban or
  deletion), which close the sockets and so the calls. The client joins again by itself when its connection fails,
  its socket comes back or the network does, three times before it gives up.

## Memory budgets

The reason kipitchat exists, so tests hold the numbers:

- **Client:** a Playwright test opens a channel with 10 000 messages, scrolls to the top and back, and fails if the
  JS heap (`performance.memory`, Chromium) passes 60 MB.
- **Server:** `make bench-memory` measures the server (Linux, `/proc`); on a Ryzen 7 7700X:
  - **The whole server** (`TestServerMemory`): `wire()` on SQLite with voice on, in a process of its own (the test
    binary). Idle, 1.2 MB of heap and 26 MB RSS. 125 people signed up in one community, 2.6 MB and 32 MB. Holding
    their 1 000 sockets (8 tabs each), 22.6 MB of heap and 87 MB RSS: 20.5 KB of heap and about 55 KB RSS a socket,
    2 goroutines each (their 8 KB stacks are most of the RSS). Then 10 of them send a message each every 1.25 s,
    10 times (12.5 s, within the sends limit), every one reaching every socket (100 000 frames): 22.8 MB of heap,
    99 MB RSS, 13 % of a core. Fails above the
    budget, 30 MB of heap for the 1 000 sockets: within it, at 20 MB.
  - **The hub alone** (`BenchmarkIdleSockets`, in-process): 1 000 idle sockets, 17.0 MB of heap (17.4 KB each) and
    10 MB of goroutine stacks; fails above 30 MB. `TestIdleSocketsHeap` holds 200 in every test run.
  - **Voice** (`BenchmarkVoiceRoom`, the SFU alone in a process): 25 people in a voice channel, each sending 50
    packets a second. About 12.4 MB of heap (440 KB a person) and 44 to 46 MB RSS whoever talks; CPU 3 % of a core
    with all 25 muted, 3.4 % with one talking, 6.2 % with three, 34 % with all 25 (600 forwarded streams); 41
    goroutines a person (mostly the RTCP reads of its 24 tracks). A client offering many host addresses multiplies
    the STUN checks, and pion's UDP mux holds 8 KB a queued packet: the server keeps one local address. 2 000
    strangers' TCP connections to the voice port, each a STUN binding naming no peer, held 6 000 goroutines and 41
    MB of heap for 30 s before the TCP caps; now 768 goroutines and 6 MB at most, gone in 3 s.
    With 24 of them watching a screen of 2.5 Mbit/s and three talking: 4 MB of heap and 9 MB RSS more than without it,
    and 15 % of a core.
  - **The binary** is 22.3 MB (17.5 before voice: pion's code) and idles at 23.3 MB RSS, 24.3 MB once it served the
    app. The push queue holds message ids only (1024 at most) and at most 32 sends are in flight. The GIF cache holds
    the file URLs of 1024 GIFs at most, about 0.5 MB full (`TestCacheMemory`).
- No library goes in for a few lines: markdown, emoji shortcodes and the time format are our own small code with
  vitest tests.

## Testing

kipitfit's five layers and rules, unchanged (`make cover`, `make e2e`, `make lint` pass before a change is done),
plus:

- **Socket contract:** `internal/delivery/ws` unit tests run the hub on fakes (sessions, audiences, typing): who
  gets which event, nothing for non-members, the limits, heartbeats and session checks, the order of a removal. The
  journeys (`cmd/kipitchat/journey_socket_test.go`) run it on the real store through `wire()`.
- **Voice journey:** `cmd/kipitchat/journey_voice_test.go` joins pion clients (`infrastructure/sfu/sfutest`) through
  the real `wire()` and checks audio packets reach the others, the talking state, mute, the IDORs, and that each way
  of losing access stops the media both ways at once. `infrastructure/sfu` tests the SFU on loopback (UDP and TCP,
  the timeouts, the limits) and counts goroutines and peers after 20 joins and leaves; `usecase/voice` races joins,
  leaves and kicks.
- **UI voice:** Playwright in Chromium with fake media (`--use-fake-device-for-media-stream`, on voice port 8197):
  two pages join a voice channel, see each other talking, mute, deafen, push-to-talk and leave; one click in the
  channel list joins; the microphone is tested and picked; it is asked for on a join or a test only; refused or
  missing, the call says why. WebKit has no fake microphone: it runs the text
  journeys, and voice on an iPhone is tested by hand (the PR's checklist).
- **Screens:** `infrastructure/sfu` tests the packets, those sent again and a poor link on loopback;
  `journey_screens_test.go` who may watch, and that a kick and a ban stop the packets at once. In Chromium, one page shares
  its fake screen and another, at phone size, watches it. Playwright's WebKit decodes the video but paints no media stream,
  so watching on an iPhone is tested by hand.
- **Calls:** `usecase/voice` tests the ringing on a fake clock, `journey_calls_test.go` the calls through `wire()`. In
  the browser, a call ringing, declined and missed runs on both engines (the caller a bare socket), an answered one on
  Chromium.
- **Sounds:** vitest has which sound each change plays, on a fake AudioContext and fake locks; the browser journeys
  note every note two people's pages start. An iPhone is tried by hand.
- Two-browser journeys for live messages: one page sends, the other sees it without reloading.

## Build order

One PR stack per phase.

0. **`kipitid/accounts` and `@kipit-labs/accounts`** — in the kipitid repo (kipitid#74, see Shared accounts);
   kipitid, then kipitfit and kipitrek move onto them.
1. **Skeleton from kipitfit** — config, ids, sqlite, accounts from the module, kipitid sign-in, middleware, embed,
   React shell with both layouts, i18n with the missing-key tests. Docker image, CI, release workflow. Slot 7
   added to the kipit-labs site.
2. **Communities and channels** — create, invite links, join, roles, kick and ban, channels.
3. **Messages and the socket** — send, edit, delete, reply, history, the hub, typing, the markdown parser, the
   client memory cap and the client RAM test.
4. **Unreads and push** — read states, mention counts, notify levels, Web Push.
5. **Voice** — SFU, signalling, join and leave, mute and deafen, talking ring, push-to-talk, the voice journeys.
   Tested on a real iPhone and Android phone before it's called done.
   `Permissions-Policy` in `internal/delivery/http/headers.go` says `microphone=()` until then: open it to `(self)`.
6. **PWA polish** — install card, offline shell, server memory benchmarks.
7. **After v1** — private messages and calls between friends (done), pictures (done), other files (done).

## Open questions

- **iPhone voice in the background** — iOS may stop the microphone when the PWA leaves the screen; to measure in
  phase 5, and say so in the app if it does.
