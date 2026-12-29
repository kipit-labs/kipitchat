package voice

import (
	"context"
	"errors"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// joined is a tab of who, in the channel.
func (f *fixture) joined(t *testing.T, who, channel string) *tab {
	t.Helper()
	c := newTab("tab-"+who, who)
	if err := f.s.Join(context.Background(), c.Client, channel); err != nil {
		t.Fatal(err)
	}
	return c
}

func (f *fixture) screens(t *testing.T, when string, shared, watched int) {
	t.Helper()
	if s, w := f.sfu.open(); s != shared || w != watched {
		t.Errorf("%s: %d screens shared and %d watched, want %d and %d", when, s, w, shared, watched)
	}
}

func check(t *testing.T, what string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) || want == nil && got != nil {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

// Those of a call watch a screen shared in it, and no one else; its end reaches them.
func TestScreens(t *testing.T) {
	f := newFixture()
	f.st.members["c1/dee"] = true
	check(t, "sharing out of a call", f.s.Share("tab-ana", 1), domain.ErrNotFound)
	check(t, "watching out of a call", f.s.Watch("tab-bo", 2, "ana"), domain.ErrNotFound)
	ana, bo := f.joined(t, "ana", "v1"), f.joined(t, "bo", "v1")
	_, cy := f.joined(t, "dee", "v2"), f.joined(t, "cy", "w1")
	check(t, "watching no screen", f.s.Watch("tab-bo", 2, "ana"), domain.ErrNotFound)
	check(t, "sharing", f.s.Share("tab-ana", 1), nil)
	if p := f.ev.last(); p.UserID != "ana" || !p.Sharing {
		t.Errorf("state %+v", p)
	}
	check(t, "watching", f.s.Watch("tab-bo", 2, "ana"), nil)
	check(t, "watching again", f.s.Watch("tab-bo", 3, "ana"), nil)
	check(t, "answer for the screen before it", f.s.AnswerScreen("tab-bo", 2, "x"), domain.ErrNotFound)
	f.s.StopScreen("tab-bo", 2)
	f.screens(t, "watched", 1, 1)
	check(t, "watching oneself", f.s.Watch("tab-ana", 2, "ana"), domain.ErrNotFound)
	check(t, "from another channel", f.s.Watch("tab-dee", 2, "ana"), domain.ErrNotFound)
	check(t, "from another community", f.s.Watch("tab-cy", 2, "ana"), domain.ErrNotFound)
	if got := cy.told(); got != "" {
		t.Errorf("cy heard %q", got)
	}
	check(t, "answer", f.s.AnswerScreen("tab-bo", 3, "a"), nil)
	check(t, "candidate", f.s.ScreenCandidate("tab-ana", 1, domain.ICECandidate{Candidate: "b"}), nil)
	check(t, "answer for a screen he doesn't share", f.s.AnswerScreen("tab-bo", 1, "x"), domain.ErrNotFound)
	check(t, "candidate for one she doesn't watch", f.s.ScreenCandidate("tab-ana", 2, domain.ICECandidate{}), domain.ErrNotFound)

	f.s.StopScreen("tab-bo", 3)
	f.screens(t, "Bo stopped", 1, 0)
	check(t, "watching", f.s.Watch("tab-bo", 2, "ana"), nil)
	_, _ = ana.told(), bo.told()
	f.s.StopScreen("tab-ana", 1)
	f.s.StopScreen("tab-ana", 1)
	f.s.StopScreen("nobody", 1)
	f.screens(t, "Ana stopped", 0, 0)
	if a, b := ana.told(), bo.told(); a != "" || b != "2 end: <nil>" {
		t.Errorf("told ana %q, bo %q", a, b)
	}
	if f.ev.last().Sharing {
		t.Error("still sharing")
	}
}

// Leaving, a kick, a deleted channel: every way out of a call goes through drop, and ends its screens.
func TestScreensDropped(t *testing.T) {
	for name, drop := range map[string]func(*Service){
		"leave":   func(s *Service) { s.Leave("tab-ana") },
		"kick":    func(s *Service) { s.DropMember("c1", "ana") },
		"account": func(s *Service) { s.DropUser("ana") },
		"join elsewhere": func(s *Service) {
			_ = s.Join(context.Background(), newTab("phone", "ana").Client, "v2")
		},
	} {
		f := newFixture()
		f.joined(t, "ana", "v1")
		bo := f.joined(t, "bo", "v1")
		check(t, name, errors.Join(f.s.Share("tab-ana", 1), f.s.Share("tab-bo", 1), f.s.Watch("tab-bo", 2, "ana"), f.s.Watch("tab-ana", 2, "bo")), nil)
		f.screens(t, name, 2, 2)
		_ = bo.told()
		drop(f.s)
		f.screens(t, name, 1, 0)
		if got := bo.told(); got != "2 end: <nil>" {
			t.Errorf("%s: bo told %q", name, got)
		}
	}
}

// The server's limits, and what the SFU ends or refuses.
func TestScreenLimits(t *testing.T) {
	f := newFixture()
	ana := f.joined(t, "ana", "v1")
	f.joined(t, "bo", "v1")
	f.joined(t, "cy", "w1")
	check(t, "two", errors.Join(f.s.Share("tab-ana", 1), f.s.Share("tab-bo", 1)), nil)
	check(t, "a third, anywhere", f.s.Share("tab-cy", 1), ErrScreensFull)
	check(t, "another in place of hers", f.s.Share("tab-ana", 1), nil)

	check(t, "watching", f.s.Watch("tab-ana", 2, "bo"), nil)
	_ = ana.told()
	var shared, watched domain.ScreenEvents
	for id, sc := range f.sfu.screens {
		if id == f.s.calls["tab-ana"].share.id {
			shared = sc.ev
		} else if sc.of != "" {
			watched = sc.ev
		}
	}
	watched.Ended(domain.ErrScreenSlow)
	shared.Ended(domain.ErrScreenFailed)
	shared.Ended(domain.ErrScreenFailed) // late: nothing
	if got := ana.told(); got != "2 end: "+domain.ErrScreenSlow.Error()+", 1 end: "+domain.ErrScreenFailed.Error() {
		t.Errorf("told %q", got)
	}
	f.screens(t, "ended", 1, 0)

	broken := errors.New("broken")
	f.sfu.fail = broken
	check(t, "the SFU fails sharing", f.s.Share("tab-ana", 1), broken)
	check(t, "the SFU fails watching", f.s.Watch("tab-ana", 2, "bo"), broken)
	f.sfu.fail = nil
	for range screensPerMinute {
		_ = f.s.Watch("tab-ana", 2, "bo")
	}
	check(t, "too often", f.s.Watch("tab-ana", 2, "bo"), domain.ErrLimited)
	check(t, "too often", f.s.Share("tab-ana", 1), domain.ErrLimited)
	f.s.maxScreens = 0
	check(t, "off", f.s.Share("tab-bo", 1), ErrScreensOff)
}
