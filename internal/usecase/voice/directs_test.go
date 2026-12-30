package voice

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/directs"
)

// in has who join conversation d1's call on a tab of theirs.
func (f *fixture) in(t *testing.T, who string) *tab {
	t.Helper()
	c := newTab("tab-"+who, who)
	if err := f.s.Join(context.Background(), c.Client, "d1"); err != nil {
		t.Fatal(err)
	}
	return c
}

// ringing is who rings in bo's conversations, and how many are in their calls.
func (f *fixture) ringing(t *testing.T) (who []string, in int) {
	t.Helper()
	ps, err := f.s.Directs(context.Background(), "bo")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.Ringing {
			who = append(who, p.UserID)
		}
	}
	return who, len(ps)
}

// Ana calls: it rings Bo once, until Bo answers, and never again in that call, whoever leaves and comes back to it.
func TestDirectCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture()
		ana := f.in(t, "ana")
		if who, _ := f.ringing(t); !slices.Equal(who, []string{"ana"}) {
			t.Fatalf("ringing %v", who)
		}
		f.in(t, "bo")
		if who, in := f.ringing(t); len(who) != 0 || in != 2 {
			t.Errorf("answered: %v ringing, %d in", who, in)
		}
		if p := f.ev.last(); p.UserID != "ana" || p.Ringing || p.CommunityID != "" {
			t.Errorf("told of the answer: %+v", p)
		}
		time.Sleep(2 * ringFor)
		f.s.Leave("tab-bo")
		if who, in := f.ringing(t); len(who) != 0 || in != 1 || len(ana.ended()) != 0 {
			t.Errorf("bo left: %v ringing, %d in, ana's ended %v", who, in, ana.ended())
		}
		f.in(t, "bo")
		if !slices.Equal(f.ev.rings, []string{"d1/ana"}) {
			t.Errorf("rings %v", f.ev.rings)
		}
	})
}

func TestDirectCallNotTaken(t *testing.T) {
	ctx := context.Background()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture()
		ana := f.in(t, "ana")
		time.Sleep(ringFor - time.Second)
		if who, _ := f.ringing(t); len(who) != 1 {
			t.Error("stopped ringing early")
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if err := ana.ended(); len(err) != 1 || !errors.Is(err[0], ErrNoAnswer) || f.s.Calls() != 0 {
			t.Errorf("unanswered: %v, %d calls", err, f.s.Calls())
		}

		ana = f.in(t, "ana")
		if err := f.s.Decline(ctx, "cy", "d1"); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("cy declines: %v", err)
		}
		if err := f.s.Decline(ctx, "ana", "d1"); err != nil || f.s.Calls() != 1 {
			t.Errorf("ana declines her own: %v, %d calls", err, f.s.Calls())
		}
		if err := f.s.Decline(ctx, "bo", "d1"); err != nil {
			t.Fatal(err)
		}
		if err := ana.ended(); len(err) != 1 || !errors.Is(err[0], ErrDeclined) || f.s.Calls() != 0 {
			t.Errorf("declined: %v, %d calls", err, f.s.Calls())
		}

		// Declined too late, the call goes on; a hang-up's timer touches no later call.
		f.in(t, "ana")
		f.s.Leave("tab-ana")
		time.Sleep(ringFor / 2)
		ana = f.in(t, "ana")
		time.Sleep(ringFor/2 + time.Second)
		f.in(t, "bo")
		if err := f.s.Decline(ctx, "bo", "d1"); err != nil || f.s.Calls() != 2 || len(ana.ended()) != 0 {
			t.Errorf("declined once answered: %v, %d calls, %v", err, f.s.Calls(), ana.ended())
		}
		time.Sleep(ringFor)
	})
}

// The call is the two friends': no one else joins or sees it, and it ends when they part.
func TestDirectCallAccess(t *testing.T) {
	ctx := context.Background()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture()
		ana, bo := f.in(t, "ana"), f.in(t, "bo")
		if err := f.s.Join(ctx, newTab("x", "cy").Client, "d1"); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("cy joins: %v", err)
		}
		if ps, err := f.s.Directs(ctx, "cy"); err != nil || len(ps) != 0 {
			t.Errorf("cy sees %+v, %v", ps, err)
		}
		f.s.DropUnfriended(ctx, "ana", "bo")
		if f.s.Calls() != 2 {
			t.Error("friends' call dropped")
		}
		f.st.unfriend()
		f.s.DropUnfriended(ctx, "ana", "bo")
		if f.s.Calls() != 0 || len(ana.ended()) != 1 || len(bo.ended()) != 1 {
			t.Errorf("%d calls, ended %v and %v", f.s.Calls(), ana.ended(), bo.ended())
		}
		if err := f.s.Join(ctx, ana.Client, "d1"); !errors.Is(err, directs.ErrNotFriends) {
			t.Errorf("ana calls bo, no friend: %v", err)
		}
	})
}

// A call that stops ringing with no word from the other is missed, whatever stopped it; one answered, on any device,
// declined, or cut by the server isn't, nor one its caller goes on with from another tab.
func TestMissedCall(t *testing.T) {
	ctx := context.Background()
	leave := func(f *fixture) { f.s.Leave("tab-ana") }
	answered := func(f *fixture) { _ = f.s.Join(ctx, newTab("tab-bo", "bo").Client, "d1") }
	again := func(client, channel string) func(f *fixture) {
		return func(f *fixture) { _ = f.s.Join(ctx, newTab(client, "ana").Client, channel) }
	}
	for name, c := range map[string]struct {
		do     []func(f *fixture)
		missed int
	}{
		"hung up, or the socket closed": {[]func(f *fixture){leave}, 1},
		"no one answers":                {[]func(f *fixture){func(*fixture) { time.Sleep(ringFor + time.Second) }}, 1},
		"the connection drops": {[]func(f *fixture){func(f *fixture) {
			_, p, _ := f.sfu.byUser("ana")
			p.ev.Ended(errors.New("ICE failed"))
		}}, 1},
		"left for a voice channel":       {[]func(f *fixture){again("tab-ana", "v1")}, 1},
		"left for another, on a new tab": {[]func(f *fixture){again("tab-2", "v1")}, 1},
		"two in a row":                   {[]func(f *fixture){leave, again("tab-ana", "d1"), leave}, 2},
		"declined":                       {[]func(f *fixture){func(f *fixture) { _ = f.s.Decline(ctx, "bo", "d1") }}, 0},
		"answered, then hung up":         {[]func(f *fixture){answered, leave}, 0},
		"answered, the other leaving":    {[]func(f *fixture){answered, func(f *fixture) { f.s.Leave("tab-bo") }, leave}, 0},
		"joined again from its tab":      {[]func(f *fixture){again("tab-ana", "d1")}, 0},
		"joined again from another tab":  {[]func(f *fixture){again("tab-2", "d1")}, 0},
		"unfriended or blocked": {[]func(f *fixture){func(f *fixture) {
			f.st.unfriend()
			f.s.DropUnfriended(ctx, "bo")
		}}, 0},
		"the caller's account gone": {[]func(f *fixture){func(f *fixture) { f.s.DropUser("ana") }}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFixture()
				f.in(t, "ana")
				for _, do := range c.do {
					do(f)
				}
				synctest.Wait()
				if got := f.ev.misses(); len(got) != c.missed || slices.ContainsFunc(got, func(m string) bool { return m != "d1/ana" }) {
					t.Errorf("missed %v, want %d of Ana's", got, c.missed)
				}
				time.Sleep(2 * ringFor) // no timer left behind
			})
		})
	}
}
