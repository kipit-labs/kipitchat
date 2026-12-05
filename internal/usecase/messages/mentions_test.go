package messages

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// The web app's parser is tested on the same cases (web/src/lib/mentions.test.ts): both find the same mentions.
func TestMentions(t *testing.T) {
	raw, err := os.ReadFile("../../../web/src/lib/mention-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Body     string
		Mentions []string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := Mentions(c.Body); !slices.Equal(got, c.Mentions) && len(got)+len(c.Mentions) > 0 {
			t.Errorf("Mentions(%q) = %q, want %q", c.Body, got, c.Mentions)
		}
	}
}

// Hostile bodies, longer than any message, parse in linear time, as the web app's do.
func TestMentionsHostile(t *testing.T) {
	for name, body := range map[string]string{
		"dots":     "@" + strings.Repeat(".", 100_000),
		"brackets": strings.Repeat("[", 50_000) + "](javascript:x)",
		"marks":    strings.Repeat("**a ", 25_000),
		"urls":     strings.Repeat("http://x", 12_500),
		"ticks":    strings.Repeat("`a", 50_000),
		"mentions": strings.Repeat("@a ", 33_000),
		"long URL": "[a](https://" + strings.Repeat("a", 100_000) + "\\)",
		"escapes":  "https://a" + strings.Repeat("/%41", 25_000) + "%",
		"astral":   strings.Repeat("𠀀_", 50_000),
	} {
		start := time.Now()
		Mentions(body)
		if d := time.Since(start); d > time.Second {
			t.Errorf("%s: %v", name, d)
		}
	}
}

func TestHandle(t *testing.T) {
	for name, want := range map[string]string{"Ana K.": "AnaK", "Zoë": "Zoë", "O'Brien-2": "OBrien-2", "j.doe": "j.doe", "🙂": "", "राम": "राम", "Zoe\u0308": "Zoe\u0308"} {
		if got := Handle(name); got != want {
			t.Errorf("Handle(%q) = %q, want %q", name, got, want)
		}
	}
}

// A message mentions the members it names by handle, in any case, all of them for @everyone from an admin or the
// owner (text from a member), and the author of the message it replies to; never its author. An edit changes who it
// mentions; a delete takes them all away.
func TestSendMentions(t *testing.T) {
	s, msgs, _ := club(t)
	at := time.Now()
	s.sends.Now = func() time.Time { at = at.Add(sendWindow); return at } // no rate limit
	s.allSends.Now = s.sends.Now
	for _, c := range []struct {
		me, body string
		want     []string
	}{
		{"mem", "hi @own and @ADAMIN", []string{"adm", "own"}},
		{"mem", "@mem talking to myself, `@own`", nil},
		{"mem", "@everyone listen", nil},
		{"adm", "@everyone listen", []string{"mem", "own"}},
		{"own", "@everyone and @mem", []string{"adm", "mem"}},
		{"mem", "no one", nil},
		{"mem", "@nobody", nil},
	} {
		m := send(t, s, c.me, c.body)
		if !slices.Equal(m.Mentioned, c.want) || !slices.Equal(msgs.mentions[m.ID], c.want) {
			t.Errorf("%s says %q: mentions %v, stored %v, want %v", c.me, c.body, m.Mentioned, msgs.mentions[m.ID], c.want)
		}
	}

	hers := send(t, s, "adm", "a question")
	reply, _, err := s.Send(ctx, "mem", "gen", Draft{Nonce: "r", Body: "an answer", ReplyTo: hers.ID})
	if err != nil || !slices.Equal(reply.Mentioned, []string{"adm"}) {
		t.Fatalf("reply mentions %v, %v", reply.Mentioned, err)
	}
	own, _, _ := s.Send(ctx, "adm", "gen", Draft{Nonce: "r2", Body: "and me", ReplyTo: hers.ID})
	if len(own.Mentioned) != 0 {
		t.Errorf("replying to oneself mentions %v", own.Mentioned)
	}

	m := send(t, s, "mem", "hi @own")
	edited, err := s.Edit(ctx, "mem", "gen", m.ID, "hi @AdaMin")
	if err != nil || !slices.Equal(edited.Mentioned, []string{"adm"}) || !slices.Equal(edited.Unmentioned, []string{"own"}) {
		t.Fatalf("edit: mentioned %v, unmentioned %v, %v", edited.Mentioned, edited.Unmentioned, err)
	}
	gone, err := s.Delete(ctx, "mem", "gen", m.ID)
	if err != nil || !slices.Equal(gone.Unmentioned, []string{"adm"}) || len(msgs.mentions[m.ID]) != 0 {
		t.Fatalf("delete: unmentioned %v, %v", gone.Unmentioned, err)
	}
}

// A message mentions MaxMentions people at most by name, the first it names; @everyone from an admin, all of them.
func TestMentionCap(t *testing.T) {
	s, _, members := club(t)
	at := time.Now()
	s.sends.Now = func() time.Time { at = at.Add(sendWindow); return at } // no rate limit
	s.allSends.Now = s.sends.Now
	var body []string
	for i := range MaxMentions + 5 {
		id := fmt.Sprintf("u%02d", i)
		members.roles[id] = domain.RoleMember
		body = append(body, "@"+id)
	}
	m, _, err := s.Send(ctx, "mem", "gen", Draft{Nonce: "cap", Body: strings.Join(body, " ") + " @own @everyone"})
	if err != nil || len(m.Mentioned) != MaxMentions || slices.Contains(m.Mentioned, "own") || slices.Contains(m.Mentioned, "u20") {
		t.Errorf("mentions %d: %v, %v", len(m.Mentioned), m.Mentioned, err)
	}
	if m, _, _ := s.Send(ctx, "adm", "gen", Draft{Nonce: "all", Body: strings.Join(body, " ") + " @everyone"}); len(m.Mentioned) != len(members.roles)-1 {
		t.Errorf("@everyone mentions %d", len(m.Mentioned))
	}
}
