package sqlite

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// subscribe has user's browser at endpoint get pushes while their session sess lasts.
func subscribe(t *testing.T, s *Store, user, sess, endpoint string) {
	t.Helper()
	isKind(t, "subscribe", s.SavePushSubscription(context.Background(), domain.PushSubscription{UserID: user, SessionID: sess,
		Name: "Phone", Endpoint: endpoint, P256dh: "k", Auth: "a"}, 10), nil)
}

// An endpoint is one browser: subscribing it again, for anyone, replaces it. A person keeps their newest browsers. Only
// those whose session lasts are listed: they are the ones getting pushes.
func TestPushSubscriptions(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	session(t, s, "s1", ana, "", time.Now())
	session(t, s, "s2", bo, "", time.Now())
	subscribe(t, s, ana, "s1", "https://push/1")
	subscribe(t, s, ana, "s1", "https://push/2")
	subscribe(t, s, bo, "s2", "https://push/1") // the browser signed into Bo's account
	if mine, _ := s.ListPushSubscriptions(ctx, ana, false); len(mine) != 1 || mine[0].Endpoint != "https://push/2" {
		t.Errorf("Ana's = %+v", mine)
	}
	if his, _ := s.ListPushSubscriptions(ctx, bo, false); len(his) != 1 || his[0].SessionID != "s2" {
		t.Errorf("Bo's = %+v", his)
	}
	isKind(t, "Bo deletes Ana's", s.DeletePushSubscription(ctx, bo, "https://push/2"), nil)
	isKind(t, "gone", s.DeletePushEndpoint(ctx, "https://push/1"), nil)
	if mine, _ := s.ListPushSubscriptions(ctx, ana, false); len(mine) != 1 {
		t.Errorf("Ana's after Bo's delete = %+v", mine)
	}
	if his, _ := s.ListPushSubscriptions(ctx, bo, false); len(his) != 0 {
		t.Errorf("Bo's after gone = %+v", his)
	}
	for i := range 4 {
		isKind(t, "more", s.SavePushSubscription(ctx, domain.PushSubscription{UserID: bo, SessionID: "s2", Endpoint: "https://push/b" +
			string(rune('0'+i)), P256dh: "k", Auth: "a"}, 3), nil)
	}
	if his, _ := s.ListPushSubscriptions(ctx, bo, false); len(his) != 3 || his[0].Endpoint != "https://push/b1" {
		t.Errorf("Bo keeps = %+v", his)
	}
	subscribe(t, s, ana, "gone", "https://push/signed-out")
	if mine, _ := s.ListPushSubscriptions(ctx, ana, false); len(mine) != 1 {
		t.Errorf("a browser whose session ended is listed: %+v", mine)
	}
	isKind(t, "no such user", s.SavePushSubscription(ctx, domain.PushSubscription{UserID: "nobody", Endpoint: "https://push/x"}, 3),
		domain.ErrNotFound)
}

// endpoints are the endpoints a message pushes to, sorted.
func endpoints(t *testing.T, s *Store, message string) []string {
	t.Helper()
	ts, err := s.PushTargets(context.Background(), message, false)
	isKind(t, "targets", err, nil)
	var out []string
	for _, x := range ts {
		out = append(out, x.Subscription.Endpoint)
	}
	return slices.Sorted(slices.Values(out))
}

// A message pushes to the browsers, with a live session, of its community's members but its author and the banned,
// whose level asks for it: all, or mentions when it mentions them; a channel's level over the community's. A deleted
// message pushes to no one.
func TestPushTargets(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy, dee, out := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy"), newUser(t, s, "Dee"), newUser(t, s, "Out")
	club := newCommunity(t, s, ana)
	gen := general(t, s, club)
	for _, u := range []string{bo, cy, dee} {
		member(t, s, club, ana, u)
	}
	for _, u := range []string{ana, bo, cy, dee, out} {
		session(t, s, "sess-"+u, u, "", time.Now())
		subscribe(t, s, u, "sess-"+u, "https://push/"+u)
	}
	session(t, s, "old-bo", bo, "", time.Now().Add(-time.Hour))
	_, err := s.db.ExecContext(ctx, "UPDATE sessions SET expires_at = ? WHERE id = 'old-bo'", now().Add(-time.Minute))
	isKind(t, "expire", err, nil)
	subscribe(t, s, bo, "old-bo", "https://push/bo-old")
	subscribe(t, s, cy, "signed-out", "https://push/cy-old")

	m := domain.Message{ID: ids.New(), ChannelID: gen, AuthorID: ana, Nonce: ids.New(), Body: "@Bo hi"}
	_, err = s.CreateMessage(ctx, m, []string{bo})
	isKind(t, "send", err, nil)
	if got := endpoints(t, s, m.ID); !slices.Equal(got, []string{"https://push/" + bo}) {
		t.Errorf("by default, the mentioned: %v", got)
	}
	ts, _ := s.PushTargets(ctx, m.ID, false)
	if x := ts[0]; x.AuthorName != "Ana" || x.ChannelName != "general" || x.CommunityName != "Club" || x.Body != "@Bo hi" ||
		x.ChannelID != gen || x.CommunityID != club || x.Subscription.UserID != bo {
		t.Errorf("target = %+v", x)
	}

	isKind(t, "cy all", s.SetCommunityNotify(ctx, club, cy, domain.NotifyAll), nil)
	isKind(t, "bo none here", s.SetChannelNotify(ctx, bo, gen, domain.NotifyNone), nil)
	isKind(t, "dee all here", s.SetChannelNotify(ctx, dee, gen, domain.NotifyAll), nil)
	isKind(t, "dee none in the community", s.SetCommunityNotify(ctx, club, dee, domain.NotifyNone), nil)
	isKind(t, "ana all", s.SetCommunityNotify(ctx, club, ana, domain.NotifyAll), nil)
	if got := endpoints(t, s, m.ID); !slices.Equal(got, sorted([]string{"https://push/" + cy, "https://push/" + dee})) {
		t.Errorf("by levels: %v", got)
	}

	banned := time.Now()
	isKind(t, "ban dee", s.SetBan(ctx, dee, &banned, "spam"), nil)
	isKind(t, "kick cy", s.RemoveMember(ctx, club, cy, ana), nil)
	if got := endpoints(t, s, m.ID); len(got) != 0 {
		t.Errorf("banned and kicked: %v", got)
	}
	_, err = s.DeleteMessage(ctx, gen, m.ID, ana)
	isKind(t, "delete", err, nil)
	if got := endpoints(t, s, m.ID); len(got) != 0 {
		t.Errorf("deleted: %v", got)
	}
}

// A browser stops getting pushes when its session stops counting as signed in: unused past the accounts module's idle
// limit, or, local sign-in off, signed in otherwise than at the provider.
func TestPushTargetsLiveSessions(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo, cy := newUser(t, s, "Ana"), newUser(t, s, "Bo"), newUser(t, s, "Cy")
	club := newCommunity(t, s, ana)
	gen := general(t, s, club)
	member(t, s, club, ana, bo)
	member(t, s, club, ana, cy)
	session(t, s, "bo-idle", bo, "", time.Now().Add(-accounts.IdleTTL-time.Minute))
	subscribe(t, s, bo, "bo-idle", "https://push/bo-idle")
	session(t, s, "bo-local", bo, "", time.Now())
	subscribe(t, s, bo, "bo-local", "https://push/bo-local")
	isKind(t, "cy at the provider", s.CreateSession(ctx, accounts.Session{ID: "cy-ext", TokenHash: "cy-ext", UserID: cy, AMR: []string{"pwd", "ext"},
		CreatedAt: time.Now(), LastUsedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}), nil)
	subscribe(t, s, cy, "cy-ext", "https://push/cy-ext")
	m := domain.Message{ID: ids.New(), ChannelID: gen, AuthorID: ana, Nonce: ids.New(), Body: "@everyone"}
	_, err := s.CreateMessage(ctx, m, []string{bo, cy})
	isKind(t, "send", err, nil)

	if got := endpoints(t, s, m.ID); !slices.Equal(got, []string{"https://push/bo-local", "https://push/cy-ext"}) {
		t.Errorf("local sign-in on: %v", got)
	}
	ts, err := s.PushTargets(ctx, m.ID, true)
	isKind(t, "targets", err, nil)
	if len(ts) != 1 || ts[0].Subscription.Endpoint != "https://push/cy-ext" {
		t.Errorf("local sign-in off: %+v", ts)
	}
	if bos, _ := s.ListPushSubscriptions(ctx, bo, false); len(bos) != 1 || bos[0].Endpoint != "https://push/bo-local" {
		t.Errorf("Bo's listed: %+v", bos)
	}
	if bos, _ := s.ListPushSubscriptions(ctx, bo, true); len(bos) != 0 {
		t.Errorf("Bo's listed, local sign-in off: %+v", bos)
	}
}

// A long message is read once, cut to its excerpt, and shared by its targets: not copied per browser.
func TestPushTargetsShareTheExcerpt(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, bo := newUser(t, s, "Ana"), newUser(t, s, "Bo")
	club := newCommunity(t, s, ana)
	member(t, s, club, ana, bo)
	session(t, s, "sess-bo", bo, "", time.Now())
	for _, d := range []string{"a", "b", "c"} {
		subscribe(t, s, bo, "sess-bo", "https://push/"+d)
	}
	m := domain.Message{ID: ids.New(), ChannelID: general(t, s, club), AuthorID: ana, Nonce: ids.New(), Body: strings.Repeat("é", 4000)}
	_, err := s.CreateMessage(ctx, m, []string{bo})
	isKind(t, "send", err, nil)
	ts, err := s.PushTargets(ctx, m.ID, false)
	isKind(t, "targets", err, nil)
	if len(ts) != 3 || ts[0].Body != strings.Repeat("é", 400) {
		t.Fatalf("%d targets, body of %d bytes", len(ts), len(ts[0].Body))
	}
	for _, x := range ts[1:] {
		if unsafe.StringData(x.Body) != unsafe.StringData(ts[0].Body) {
			t.Error("each target has its own copy of the body")
		}
	}
}
