package voice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/directs"
	"github.com/kipit-labs/kipitchat/internal/usecase/limit"
)

type fixture struct {
	s   *Service
	sfu *fakeSFU
	st  *store
	ev  *events
}

// newFixture has community c1 with voice channels v1 and v2 and text channel t1, community c2 with voice channel w1;
// ana and bo are members of c1, cy of c2; ana and bo
// have private conversation d1.
func newFixture() *fixture {
	st := &store{channels: map[string]domain.Channel{
		"v1": {ID: "v1", CommunityID: "c1", Kind: domain.ChannelVoice},
		"v2": {ID: "v2", CommunityID: "c1", Kind: domain.ChannelVoice},
		"t1": {ID: "t1", CommunityID: "c1", Kind: domain.ChannelText},
		"w1": {ID: "w1", CommunityID: "c2", Kind: domain.ChannelVoice},
		"d1": {ID: "d1", Kind: domain.ChannelText},
	}, directs: map[string][2]string{"d1": {"ana", "bo"}}, members: map[string]bool{"c1/ana": true, "c1/bo": true, "c2/cy": true}}
	f := &fixture{sfu: newFakeSFU(), st: st, ev: &events{}}
	f.s = NewService(f.sfu, st, communities.NewService(st), directs.NewService(st), 2, f.ev.Events())
	return f
}

// tab is a socket: what it got.
type tab struct {
	Client
	mu     sync.Mutex
	offers []string
	ends   []error
	// screens are what it was told of its screens: "share offer", "watch end: <error>"
	screens []string
}

func newTab(id, user string) *tab {
	t := &tab{}
	t.Client = Client{ID: id, User: user, Name: user,
		Offer:       func(sdp string) { t.mu.Lock(); t.offers = append(t.offers, sdp); t.mu.Unlock() },
		Ended:       func(err error) { t.mu.Lock(); t.ends = append(t.ends, err); t.mu.Unlock() },
		ScreenOffer: func(side Side, sdp string) { t.heard(string(side) + " " + sdp) },
		ScreenEnded: func(side Side, err error) { t.heard(fmt.Sprintf("%s end: %v", side, err)) }}
	return t
}

func (t *tab) heard(what string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.screens = append(t.screens, what)
}

// told is what the tab was told of its screens since last asked.
func (t *tab) told() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	defer func() { t.screens = nil }()
	return strings.Join(t.screens, ", ")
}

func (t *tab) ended() []error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]error(nil), t.ends...)
}

func TestJoin(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	ana := newTab("tab-ana", "ana")
	if err := f.s.Join(ctx, ana.Client, "v1"); err != nil {
		t.Fatal(err)
	}
	if len(ana.offers) != 1 {
		t.Errorf("offers %v", ana.offers)
	}
	if p := f.ev.last(); p.UserID != "ana" || p.ChannelID != "v1" || p.CommunityID != "c1" || p.Name != "ana" {
		t.Errorf("state %+v", p)
	}
	ps, err := f.s.Participants(ctx, "bo", "c1")
	if err != nil || len(ps) != 1 || ps[0].UserID != "ana" {
		t.Errorf("participants %+v %v", ps, err)
	}
	if _, err := f.s.Participants(ctx, "cy", "c1"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("participants for an outsider: %v", err)
	}
	for _, tc := range []struct{ who, channel string }{
		{"ana", "t1"},    // a text channel
		{"ana", "nope"},  // no channel
		{"cy", "v1"},     // not a member
		{"ana", "w1"},    // another community's channel
		{"stranger", ""}, // nothing
	} {
		if err := f.s.Join(ctx, newTab("x", tc.who).Client, tc.channel); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s joining %q: %v", tc.who, tc.channel, err)
		}
	}
	if f.s.Calls() != 1 || f.sfu.count() != 1 {
		t.Errorf("%d calls, %d peers", f.s.Calls(), f.sfu.count())
	}
}

func TestOneCallPerPerson(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	first, second := newTab("tab-1", "ana"), newTab("tab-2", "ana")
	if err := f.s.Join(ctx, first.Client, "v1"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Join(ctx, second.Client, "v2"); err != nil {
		t.Fatal(err)
	}
	if ends := first.ended(); len(ends) != 1 || !errors.Is(ends[0], ErrMoved) {
		t.Errorf("first tab: %v", ends)
	}
	if got := f.ev.lefts(); len(got) != 1 || got[0] != "v1/ana" {
		t.Errorf("left %v", got)
	}
	// The same tab joining again: its old call goes quietly.
	if err := f.s.Join(ctx, second.Client, "v1"); err != nil {
		t.Fatal(err)
	}
	if len(second.ended()) != 0 || f.s.Calls() != 1 || f.sfu.count() != 1 {
		t.Errorf("ends %v, %d calls, %d peers", second.ended(), f.s.Calls(), f.sfu.count())
	}
}

func TestFull(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	for i := range MaxParticipants {
		u := fmt.Sprintf("u%d", i)
		f.st.members["c1/"+u] = true
		if err := f.s.Join(ctx, newTab("tab-"+u, u).Client, "v1"); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.s.Join(ctx, newTab("tab-ana", "ana").Client, "v1"); !errors.Is(err, ErrFull) {
		t.Errorf("26th: %v", err)
	}
	// Someone in it joining again from another tab still fits: they leave their place first.
	if err := f.s.Join(ctx, newTab("tab-u0-again", "u0").Client, "v1"); err != nil {
		t.Errorf("rejoin: %v", err)
	}
	if err := f.s.Join(ctx, newTab("tab-ana", "ana").Client, "v2"); err != nil {
		t.Errorf("another channel: %v", err)
	}
}

func TestJoinRate(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	for range joinsPerMinute {
		if err := f.s.Join(ctx, newTab("tab", "ana").Client, "v1"); err != nil {
			t.Fatal(err)
		}
	}
	var ce *domain.Error
	if err := f.s.Join(ctx, newTab("tab", "ana").Client, "v1"); !errors.As(err, &ce) || ce.Code != "rate_limited" {
		t.Errorf("past the rate: %v", err)
	}
}

func TestSignalling(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	ana := newTab("tab-ana", "ana")
	if err := f.s.Join(ctx, ana.Client, "v1"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Answer("tab-ana", "answer"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Candidate("tab-ana", domain.ICECandidate{Candidate: "c"}); err != nil {
		t.Fatal(err)
	}
	// Another socket names no peer: it has none.
	for _, err := range []error{f.s.Answer("tab-bo", "x"), f.s.Candidate("tab-bo", domain.ICECandidate{}), f.s.Mute("tab-bo", true, false)} {
		if !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("another socket: %v", err)
		}
	}
	if len(f.sfu.answers) != 1 || f.sfu.cands != 1 {
		t.Errorf("answers %v, candidates %d", f.sfu.answers, f.sfu.cands)
	}

	if err := f.s.Mute("tab-ana", false, true); err != nil {
		t.Fatal(err)
	}
	_, p, _ := f.sfu.byUser("ana")
	if !p.muted || !p.deafened {
		t.Errorf("deafened isn't muted: %+v", p)
	}
	if s := f.ev.last(); !s.Muted || !s.Deafened {
		t.Errorf("state %+v", s)
	}
	if err := f.s.Mute("tab-ana", false, false); err != nil {
		t.Fatal(err)
	}
	if _, p, _ := f.sfu.byUser("ana"); p.muted || p.deafened {
		t.Errorf("unmuted: %+v", p)
	}
}

func TestTalkingAndEnded(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	ana := newTab("tab-ana", "ana")
	if err := f.s.Join(ctx, ana.Client, "v1"); err != nil {
		t.Fatal(err)
	}
	_, p, _ := f.sfu.byUser("ana")
	p.ev.Talking(true)
	if !f.ev.last().Talking {
		t.Error("not talking")
	}
	n := len(f.ev.state)
	p.ev.Talking(true) // no change, no event
	if len(f.ev.state) != n {
		t.Error("an event for no change")
	}
	if err := f.s.Mute("tab-ana", true, false); err != nil {
		t.Fatal(err)
	}
	if s := f.ev.last(); s.Talking {
		t.Error("muted and talking")
	}

	// A word from an earlier join of the same tab is ignored.
	if err := f.s.Join(ctx, ana.Client, "v2"); err != nil {
		t.Fatal(err)
	}
	n = len(f.ev.state)
	p.ev.Talking(true)
	p.ev.Ended(domain.ErrICEFailed)
	if len(f.ev.state) != n || f.s.Calls() != 1 || len(ana.ended()) != 0 {
		t.Errorf("a stale peer counted: %d events, %d calls, ends %v", len(f.ev.state)-n, f.s.Calls(), ana.ended())
	}

	_, p, _ = f.sfu.byUser("ana")
	p.ev.Ended(domain.ErrNoMedia)
	if ends := ana.ended(); len(ends) != 1 || !errors.Is(ends[0], domain.ErrNoMedia) || f.s.Calls() != 0 {
		t.Errorf("ended: %v, %d calls", ends, f.s.Calls())
	}
}

func TestDrops(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		drop func(*Service)
		gone []string // users whose call ends
	}{
		{"member", func(s *Service) { s.DropMember("c1", "ana") }, []string{"ana"}},
		{"member of another community", func(s *Service) { s.DropMember("c2", "ana") }, nil},
		{"user", func(s *Service) { s.DropUser("bo") }, []string{"bo"}},
		{"channel", func(s *Service) { s.DropChannel("v1") }, []string{"ana"}},
		{"community", func(s *Service) { s.DropCommunity("c1") }, []string{"ana", "bo"}},
		{"barred from the channel", func(s *Service) { s.DropBarred(ctx, "ana") }, []string{"ana"}},
		{"barred from another channel", func(s *Service) { s.DropBarred(ctx, "bo") }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture()
			tabs := map[string]*tab{"ana": newTab("tab-ana", "ana"), "bo": newTab("tab-bo", "bo"), "cy": newTab("tab-cy", "cy")}
			for user, channel := range map[string]string{"ana": "v1", "bo": "v2", "cy": "w1"} {
				if err := f.s.Join(ctx, tabs[user].Client, channel); err != nil {
					t.Fatal(err)
				}
			}
			f.st.bar("v1", "ana") // for DropBarred alone: the others don't ask
			tc.drop(f.s)
			for user, tb := range tabs {
				gone := false
				for _, g := range tc.gone {
					gone = gone || g == user
				}
				_, _, in := f.sfu.byUser(user)
				if ends := tb.ended(); gone != (len(ends) == 1 && errors.Is(ends[0], domain.ErrNotFound)) || in == gone {
					t.Errorf("%s: ends %v, in the SFU %v", user, ends, in)
				}
			}
		})
	}
}

func TestSFUFails(t *testing.T) {
	f := newFixture()
	f.sfu.fail = errors.New("no port")
	if err := f.s.Join(context.Background(), newTab("tab", "ana").Client, "v1"); err == nil || f.s.Calls() != 0 {
		t.Errorf("err %v, %d calls", err, f.s.Calls())
	}
	f.s.Leave("tab") // in no call: nothing
}

// A kick racing joins and leaves: once the kick and its drop are done, the person is in no call and the SFU holds no
// peer of theirs. Run with -race.
func TestKickRacesJoin(t *testing.T) {
	ctx := context.Background()
	for range 50 {
		f := newFixture()
		f.s.joins = limit.New(1000, 1)
		var wg sync.WaitGroup
		for i := range 4 {
			wg.Go(func() {
				tb := newTab(fmt.Sprintf("tab-%d", i), "ana")
				_ = f.s.Join(ctx, tb.Client, "v1")
				if i%2 == 0 {
					f.s.Leave(tb.ID)
				}
			})
		}
		wg.Go(func() {
			f.st.kick("c1", "ana")
			f.s.DropMember("c1", "ana")
		})
		wg.Wait()
		if _, _, in := f.sfu.byUser("ana"); in || f.s.Calls() != 0 {
			t.Fatalf("kicked, still in: %d calls", f.s.Calls())
		}
	}
}

// Telling the members (a store read) holds no one up: while an event is being told, the calls still answer, and a
// speaker's talking goes in once it is.
func TestEventsOutsideTheLock(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	ana, bo := newTab("ana-tab", "ana"), newTab("bo-tab", "bo")
	if err := f.s.Join(ctx, ana.Client, "v1"); err != nil {
		t.Fatal(err)
	}
	slow, telling := make(chan struct{}), make(chan struct{})
	ev := f.ev.Events()
	f.s.events.State = func(p domain.Participant) {
		if p.UserID == "bo" {
			close(telling)
			<-slow
		}
		ev.State(p)
	}
	joined := make(chan error)
	go func() { joined <- f.s.Join(ctx, bo.Client, "v1") }()
	<-telling
	if n := f.s.Calls(); n != 2 {
		t.Errorf("%d calls while telling", n)
	}
	if err := f.s.Answer(ana.ID, "answer"); err != nil {
		t.Errorf("answer while telling: %v", err)
	}
	talked := make(chan struct{})
	go func() {
		peer, _ := f.s.peer(ana.ID)
		f.s.talking(ana.ID, peer, true)
		close(talked)
	}()
	close(slow)
	if err := <-joined; err != nil {
		t.Fatal(err)
	}
	<-talked
	if p := f.ev.last(); p.UserID != "ana" || !p.Talking {
		t.Errorf("the last told: %+v", p)
	}
}

// Someone kept out of a channel can't join it, nor see who is in it.
func TestBarred(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	if err := f.s.Join(ctx, newTab("tab-ana", "ana").Client, "v1"); err != nil {
		t.Fatal(err)
	}
	f.st.bar("v1", "bo")
	if err := f.s.Join(ctx, newTab("tab-bo", "bo").Client, "v1"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("join: %v", err)
	}
	for who, n := range map[string]int{"ana": 1, "bo": 0} {
		if ps, err := f.s.Participants(ctx, who, "c1"); err != nil || len(ps) != n {
			t.Errorf("%s sees %+v, %v", who, ps, err)
		}
	}
}
