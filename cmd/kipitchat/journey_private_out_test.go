package main

import (
	"context"
	"database/sql"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/delivery/ws"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/directs"
	"github.com/kipit-labs/kipitchat/internal/usecase/gifs"
	"github.com/kipit-labs/kipitchat/internal/usecase/messages"
)

// put has the owner add user to the private channel, or take them out.
func (p *people) put(t *testing.T, channel, user string, in bool) {
	t.Helper()
	method := "DELETE"
	if in {
		method = "PUT"
	}
	want(t, method+" member", p.owner.do(method, "/api/channels/"+channel+"/members/"+user, nil, nil), http.StatusNoContent)
}

// A member starts an upload in the channel, sends a reply with the same nonce, is taken out, then ends the upload:
// they are answered as anyone kept out, not with their reply as it is now, with what others wrote and did since.
func TestJourneyTakenOutMidUpload(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	den := privateChannel(t, p.owner, p.id, "text")
	p.put(t, den, p.memberID, true)
	quoted := say(t, p.owner, den, "nothing yet", "")

	body, w := io.Pipe()
	form := multipart.NewWriter(w)
	req, _ := http.NewRequestWithContext(t.Context(), "POST", p.member.base+"/api/channels/"+den+"/files", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	answer := make(chan response, 1)
	go func() {
		res, err := p.member.http.Do(req)
		if err != nil {
			answer <- response{body: []byte(err.Error())}
			return
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		answer <- response{status: res.StatusCode, body: raw}
	}()
	msg, _ := form.CreateFormFile("message", "blob")
	_, _ = io.WriteString(msg, `{"nonce":"held","body":"x"}`)
	file, _ := form.CreateFormFile("file", "slow.txt")
	_, _ = io.WriteString(file, strings.Repeat("a", 1<<16))
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if fs, _ := filepath.Glob(p.app.dataDir + "/pictures/*"); len(fs) > 0 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the upload didn't reach its file")
		}
	}
	var mine message
	want(t, "reply", p.member.do("POST", "/api/channels/"+den+"/messages", map[string]string{"nonce": "held", "body": "ok", "reply_to": quoted.ID}, &mine), http.StatusCreated)

	p.put(t, den, p.memberID, false)
	want(t, "out", p.member.do("GET", "/api/channels/"+den+"/messages", nil, nil), http.StatusNotFound)
	want(t, "edit", p.owner.do("PATCH", "/api/channels/"+den+"/messages/"+quoted.ID, map[string]string{"body": "SECRET since"}, nil), http.StatusOK)
	want(t, "react", p.owner.do("PUT", "/api/channels/"+den+"/messages/"+mine.ID+"/reactions/🎉", nil, nil), http.StatusNoContent)

	_ = form.Close()
	_ = w.Close()
	if r := <-answer; r.status != http.StatusNotFound || strings.Contains(r.String(), "SECRET") {
		t.Errorf("taken out, answered %d %s", r.status, r)
	}
}

// Someone taken out keeps a message's id, and a nonce of theirs: a search from it, or a send with it, elsewhere, answers
// the same whether the private channel is still there or deleted.
func TestJourneyPrivateChannelGoneUntold(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	say(t, p.owner, gen, "hello all", "")
	den := privateChannel(t, p.owner, p.id, "text")
	p.put(t, den, p.memberID, true)
	kept := say(t, p.owner, den, "in the den", "")
	want(t, "own", p.member.do("POST", "/api/channels/"+den+"/messages", map[string]string{"nonce": "mine", "body": "hi"}, nil), http.StatusCreated)
	p.put(t, den, p.memberID, false)

	var news struct{ ID string }
	want(t, "news", p.owner.do("POST", "/api/channels", map[string]string{"community_id": p.id, "kind": "text", "name": "news"}, &news), http.StatusCreated)
	probe := func(channel string) (found int, sent int) {
		return len(search(t, p.member, p.id, "hello", kept.ID)),
			p.member.do("POST", "/api/channels/"+channel+"/messages", map[string]string{"nonce": "mine", "body": "probe"}, nil).status
	}
	found, sent := probe(gen)
	want(t, "the den goes", p.owner.do("DELETE", "/api/channels/"+den, nil, nil), http.StatusNoContent)
	if f, s := probe(news.ID); f != found || s != sent {
		t.Errorf("%d found, sent %d while it was there; %d, %d since", found, sent, f, s)
	}
}

// takingOut takes the author out right after each write of theirs is saved, before it is read back.
type takingOut struct {
	*sqlite.Store
	t  *testing.T
	by string
}

func (s takingOut) out(ctx context.Context, channel, user string) {
	if err := s.RemoveFromChannel(ctx, channel, user, s.by); err != nil {
		s.t.Error(err)
	}
}

func (s takingOut) CreateMessage(ctx context.Context, m domain.Message, to []string) ([]string, error) {
	defer s.out(ctx, m.ChannelID, m.AuthorID)
	return s.Store.CreateMessage(ctx, m, to)
}

func (s takingOut) EditMessage(ctx context.Context, channel, id, by, body string, to []string) (added, removed []string, err error) {
	defer s.out(ctx, channel, by)
	return s.Store.EditMessage(ctx, channel, id, by, body, to)
}

func (s takingOut) AddReaction(ctx context.Context, channel, id, by, emoji string, limit int) (bool, error) {
	defer s.out(ctx, channel, by)
	return s.Store.AddReaction(ctx, channel, id, by, emoji, limit)
}

// A message, an edit and a reaction saved just as their author is taken out stand, so the use case gives them: the
// channel is told, and pushed the message.
func TestJourneySavedAsTakenOut(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	den := privateChannel(t, p.owner, p.id, "text")
	st := takingOut{p.app.st, t, p.ownerID}
	s := messages.NewService(st, st, st, communities.NewService(st), directs.NewService(st), gifs.NewService(nil, nil), nil, st, 0)

	p.put(t, den, p.memberID, true)
	m, created, err := s.Send(t.Context(), p.memberID, den, messages.Draft{Nonce: "n", Body: "last word"})
	if err != nil || !created || m.Body != "last word" || m.CommunityID != p.id {
		t.Errorf("sent: %+v, %v, %v", m, created, err)
	}
	p.put(t, den, p.memberID, true)
	if m, err := s.Edit(t.Context(), p.memberID, den, m.ID, "last words @Owner"); err != nil || m.Body != "last words @Owner" || !slices.Equal(m.Mentioned, []string{p.ownerID}) {
		t.Errorf("edited: %+v, %v", m, err)
	}
	p.put(t, den, p.memberID, true)
	if m, changed, err := s.React(t.Context(), p.memberID, den, m.ID, "🎉", true); err != nil || !changed || len(m.Reactions) != 1 || m.Reactions[0].Name != "Member" {
		t.Errorf("reacted: %+v, %v, %v", m, changed, err)
	}
	if ms := history(t, p.owner, den, ""); len(ms) != 1 || ms[0].Body != "last words @Owner" {
		t.Errorf("the channel reads %+v", ms)
	}
}

// Taken out as their message or edit is saved, the author is answered as anyone kept out, not with what was written since
// in the message they reply to; the channel is told of theirs. A trigger does both on the last write, the mention.
func TestJourneyAnswerAsTakenOut(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	den := privateChannel(t, p.owner, p.id, "text")
	quoted := say(t, p.owner, den, "nothing yet", "")
	p.put(t, den, p.memberID, true)
	db, err := sql.Open("sqlite", p.app.db)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), `CREATE TRIGGER out AFTER INSERT ON mentions BEGIN
		DELETE FROM channel_people WHERE channel_id = NEW.channel_id AND user_id = (SELECT author_id FROM messages WHERE id = NEW.message_id);
		UPDATE messages SET body = 'SECRET since' WHERE id = (SELECT reply_to FROM messages WHERE id = NEW.message_id); END`); err != nil {
		t.Fatal(err)
	}
	in := "/api/channels/" + den + "/messages"
	keptOut := func(what string, r response, body string) {
		t.Helper()
		if r.status != http.StatusNotFound || strings.Contains(r.String(), "SECRET") {
			t.Errorf("%s, taken out, answered %d %s", what, r.status, r)
		}
		if ms := history(t, p.owner, den, ""); ms[len(ms)-1].Body != body {
			t.Errorf("%s: the channel reads %+v", what, ms)
		}
	}
	keptOut("sent", p.member.do("POST", in, map[string]string{"nonce": "n", "body": "@Owner", "reply_to": quoted.ID}, nil), "@Owner")

	p.put(t, den, p.memberID, true)
	if _, err := db.ExecContext(t.Context(), "DELETE FROM mentions"); err != nil { // for the edit to write it again
		t.Fatal(err)
	}
	ms := history(t, p.owner, den, "")
	mine := ms[len(ms)-1]
	keptOut("edited", p.member.do("PATCH", in+"/"+mine.ID, map[string]string{"body": "@Owner again"}, nil), "@Owner again")
}

// An edit takes its link away just as its author is taken out: the link's preview goes too.
func TestJourneyPreviewEditedAsTakenOut(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	den := privateChannel(t, p.owner, p.id, "text")
	p.put(t, den, p.memberID, true)
	m := say(t, p.member, den, "https://example.com/oops", "")
	st := takingOut{p.app.st, t, p.ownerID}
	if err := st.SavePreview(t.Context(), domain.Message{ID: m.ID, ChannelID: den, Body: m.Body}, domain.Preview{URL: m.Body, Title: "Oops"}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	s := messages.NewService(st, st, st, communities.NewService(st), directs.NewService(st), gifs.NewService(nil, nil), nil, st, 0)
	if out, err := s.Edit(t.Context(), p.memberID, den, m.ID, "never mind"); err != nil || out.Preview != nil {
		t.Errorf("edited to %q, its preview: %+v, %v", out.Body, out.Preview, err)
	}
}

// deleting deletes the author's account right after their message is saved, before it is read back.
type deleting struct {
	*sqlite.Store
	t *testing.T
}

func (s deleting) CreateMessage(ctx context.Context, m domain.Message, to []string) ([]string, error) {
	got, err := s.Store.CreateMessage(ctx, m, to)
	if e := s.DeleteUser(ctx, m.AuthorID); e != nil {
		s.t.Error(e)
	}
	return got, err
}

// A message deleted before it was told isn't told as new.
func TestJourneySavedAsDeleted(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	st := deleting{p.app.st, t}
	s := messages.NewService(st, st, st, communities.NewService(st), directs.NewService(st), gifs.NewService(nil, nil), nil, st, 0)
	if m, created, err := s.Send(t.Context(), p.memberID, general(t, p.owner, p.id), messages.Draft{Nonce: "n", Body: "bye"}); created || !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("told as new: %+v, %v", m, err)
	}
}

// An admin who added themselves stays in once demoted: who is in the channel tells it beforehand.
func TestJourneyPrivateChannelAdminAdded(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	den := privateChannel(t, p.owner, p.id, "text")
	in := func() string {
		var ms []struct {
			UserID string `json:"user_id"`
			Added  bool
		}
		want(t, "who is in it", p.owner.do("GET", "/api/channels/"+den+"/members", nil, &ms), http.StatusOK)
		var out []string
		for _, m := range ms {
			if m.Added {
				out = append(out, m.UserID)
			}
		}
		return strings.Join(out, " ")
	}
	if got := in(); got != "" {
		t.Errorf("added: %s", got)
	}
	want(t, "adds themselves", p.admin.do("PUT", "/api/channels/"+den+"/members/"+p.adminID, nil, nil), http.StatusNoContent)
	if got := in(); got != p.adminID {
		t.Errorf("added: %s", got)
	}
	p.put(t, den, p.adminID, false)
	want(t, "an admin still", p.admin.do("GET", "/api/channels/"+den+"/messages", nil, nil), http.StatusOK)
	want(t, "demote", p.owner.do("PATCH", "/api/communities/"+p.id+"/members/"+p.adminID, map[string]string{"role": "member"}, nil), http.StatusNoContent)
	want(t, "out", p.admin.do("GET", "/api/channels/"+den+"/messages", nil, nil), http.StatusNotFound)
}

// Whatever the way out of the community, someone back in it isn't back in its private channels.
func TestJourneyPrivateChannelRejoin(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	den := privateChannel(t, p.owner, p.id, "text")
	say(t, p.owner, den, "secret", "")
	club := "/api/communities/" + p.id
	for how, out := range map[string]func(){
		"left": func() {
			want(t, "leave", p.member.do("DELETE", club+"/members/"+p.memberID, nil, nil), http.StatusNoContent)
		},
		"kicked": func() {
			want(t, "kick", p.owner.do("DELETE", club+"/members/"+p.memberID, nil, nil), http.StatusNoContent)
		},
		"banned": func() {
			want(t, "ban", p.owner.do("PUT", club+"/bans/"+p.memberID, map[string]string{}, nil), http.StatusNoContent)
			want(t, "unban", p.owner.do("DELETE", club+"/bans/"+p.memberID, nil, nil), http.StatusNoContent)
		},
	} {
		p.put(t, den, p.memberID, true)
		out()
		joins(t, p.member, newInvite(t, p.owner, p.id, map[string]int{}).Code)
		want(t, how+", back", p.member.do("GET", "/api/channels/"+den+"/messages", nil, nil), http.StatusNotFound, "not_found")
		if r := p.member.do("GET", club, nil, nil); strings.Contains(r.String(), den) {
			t.Errorf("%s, back: %s", how, r)
		}
	}
}

// Taken out, or demoted, a watcher's screen and a sharer's end at once.
func TestJourneyPrivateScreens(t *testing.T) {
	t.Parallel()
	app := newTestAppWith(t, func(c *config.Config) { c.PublicIP, c.MaxScreens, c.ScreenKbps = "127.0.0.1", 2, 1000 })
	adm := app.setUp(t)
	ana, bo, cy := app.join(t, adm, "ana@kipitchat.test", "Ana"), app.join(t, adm, "bo@kipitchat.test", "Bo"), app.join(t, adm, "cy@kipitchat.test", "Cy")
	var club community
	want(t, "club", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &club), http.StatusCreated)
	for _, c := range []*client{bo, cy} {
		joins(t, c, newInvite(t, ana, club.ID, map[string]int{}).Code)
	}
	den := privateChannel(t, ana, club.ID, "voice")
	boID, cyID := userID(t, bo), userID(t, cy)
	want(t, "add bo", ana.do("PUT", "/api/channels/"+den+"/members/"+boID, nil, nil), http.StatusNoContent)
	want(t, "cy admin", ana.do("PATCH", "/api/communities/"+club.ID+"/members/"+cyID, map[string]string{"role": "admin"}, nil), http.StatusNoContent)
	a, b, c := call(t, ana, den), call(t, bo, den), call(t, cy, den)
	for _, k := range []*caller{a, b, c} {
		k.Talk(true)
	}
	a.heard(t, b.id, 5)
	a.heard(t, c.id, 5)
	b.share(t)
	byA, byC := a.watch(t, b.id), c.watch(t, b.id)
	sees(t, byA, 20)
	sees(t, byC, 20)
	want(t, "demote cy", ana.do("PATCH", "/api/communities/"+club.ID+"/members/"+cyID, map[string]string{"role": "member"}, nil), http.StatusNoContent)
	c.until(t, ws.VoiceEnd)
	sees(t, byA, 5)
	n, _ := byC.Seen()
	heard := c.HeardFrom(a.id)
	sees(t, byA, 40)
	if m, _ := byC.Seen(); m != n || c.HeardFrom(a.id) != heard {
		t.Errorf("demoted, still gets the screen (%d) or the voices", m-n)
	}
	want(t, "take bo out", ana.do("DELETE", "/api/channels/"+den+"/members/"+boID, nil, nil), http.StatusNoContent)
	b.until(t, ws.VoiceEnd)
	if code := a.refused(t); code != "" {
		t.Errorf("the screen ended with %q", code)
	}
	b.s.send(`{"t":"screen.watch","d":{"n":2,"user_id":"` + a.id + `"}}`)
	if code := b.refused(t); code != "not_found" {
		t.Errorf("out, watching: %q", code)
	}
}

// Kept out, a reply to, or a read up to, a private message from a channel they are in is not found, as for no message.
func TestJourneyPrivateChannelAcross(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	den := privateChannel(t, p.owner, p.id, "text")
	m := say(t, p.owner, den, "secret", "")
	for _, id := range []string{m.ID, ids.New()} {
		for _, r := range []response{
			p.member.do("POST", "/api/channels/"+gen+"/messages", map[string]string{"nonce": ids.New(), "body": "x", "reply_to": id}, nil),
			p.member.do("PUT", "/api/channels/"+gen+"/read", map[string]string{"last_read_id": id}, nil),
			p.member.do("PUT", "/api/channels/"+gen+"/messages/"+id+"/reactions/🎉", nil, nil),
			p.member.do("GET", "/api/channels/"+gen+"/pictures/"+id, nil, nil),
			p.member.do("GET", "/api/channels/"+gen+"/files/"+id, nil, nil),
			p.member.do("GET", "/api/channels/"+gen+"/previews/"+id, nil, nil),
			p.member.do("DELETE", "/api/channels/"+gen+"/messages/"+id+"/preview", nil, nil),
		} {
			if want(t, "across", r, http.StatusNotFound, "not_found"); strings.Contains(r.String(), "secret") {
				t.Error(r)
			}
		}
	}
	// The same words whether the channel is private or none.
	var said []string
	for _, id := range []string{den, ids.New()} {
		for _, r := range []response{
			p.member.do("GET", "/api/channels/"+id+"/messages", nil, nil),
			p.member.do("PATCH", "/api/channels/"+id, map[string]string{"name": ""}, nil),
			p.member.do("PUT", "/api/channels/"+id+"/members/"+p.memberID, nil, nil),
			p.member.do("GET", "/api/search?in="+id+"&q=secret", nil, nil),
			p.member.do("PUT", "/api/channels/"+id+"/notify", map[string]string{"level": "bad"}, nil),
		} {
			said = append(said, r.String())
		}
	}
	if !slices.Equal(said[:5], said[5:]) {
		t.Errorf("told apart: %q", said)
	}
}
