package voice

import (
	"context"
	"slices"
	"sync"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// fakeSFU keeps the peers it was asked to open, and their events.
type fakeSFU struct {
	mu      sync.Mutex
	peers   map[string]fakePeer
	answers []string
	cands   int
	fail    error
	screens map[string]fakeScreen
}

// fakeScreen is a screen shared, or one watching of.
type fakeScreen struct {
	of string
	ev domain.ScreenEvents
}

type fakePeer struct {
	room, user      string
	ev              domain.PeerEvents
	muted, deafened bool
}

func newFakeSFU() *fakeSFU {
	return &fakeSFU{peers: map[string]fakePeer{}, screens: map[string]fakeScreen{}}
}

func (f *fakeSFU) Join(room, peer, user string, ev domain.PeerEvents) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.peers[peer] = fakePeer{room: room, user: user, ev: ev}
	ev.Offer("offer-" + peer)
	return nil
}

func (f *fakeSFU) get(peer string) (fakePeer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.peers[peer]
	if !ok {
		return p, domain.ErrNotFound
	}
	return p, nil
}

func (f *fakeSFU) Answer(peer, sdp string) error {
	if _, err := f.get(peer); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers = append(f.answers, sdp)
	return nil
}

func (f *fakeSFU) Candidate(peer string, _ domain.ICECandidate) error {
	if _, err := f.get(peer); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cands++
	return nil
}

func (f *fakeSFU) Mute(peer string, muted, deafened bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.peers[peer]
	if !ok {
		return domain.ErrNotFound
	}
	p.muted, p.deafened = muted, deafened
	f.peers[peer] = p
	return nil
}

func (f *fakeSFU) Leave(peer string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.peers, peer)
}

func (f *fakeSFU) Share(id string, ev domain.ScreenEvents) error { return f.Watch(id, "", ev) }

func (f *fakeSFU) Watch(id, of string, ev domain.ScreenEvents) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.screens[id] = fakeScreen{of, ev}
	ev.Offer("offer")
	return nil
}

func (f *fakeSFU) AnswerScreen(id, sdp string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.screens[id]; !ok {
		return domain.ErrNotFound
	}
	f.answers = append(f.answers, sdp)
	return nil
}

func (f *fakeSFU) ScreenCandidate(id string, c domain.ICECandidate) error {
	return f.AnswerScreen(id, c.Candidate)
}

func (f *fakeSFU) StopScreen(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.screens, id)
	for w, s := range f.screens {
		if s.of == id {
			delete(f.screens, w)
		}
	}
}

// open is how many screens are shared, and watched.
func (f *fakeSFU) open() (shared, watched int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.screens {
		if s.of == "" {
			shared++
		} else {
			watched++
		}
	}
	return shared, watched
}

// byUser is the user's peer: its id and what it is.
func (f *fakeSFU) byUser(user string) (string, fakePeer, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, p := range f.peers {
		if p.user == user {
			return id, p, true
		}
	}
	return "", fakePeer{}, false
}

func (f *fakeSFU) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.peers)
}

// store holds the channels, who is a member of which community, and the two of each private conversation.
type store struct {
	domain.CommunityRepository
	domain.ChannelRepository
	domain.DirectRepository
	directs  map[string][2]string // channel → its two
	apart    bool                 // friends no more
	mu       sync.Mutex
	channels map[string]domain.Channel
	members  map[string]bool // community/user
	barred   map[string]bool // channel/user
}

// Channel is found by those in it: the members of its community, but those barred from it, or the two of a conversation.
func (s *store) Channel(_ context.Context, me, id string) (domain.Channel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.channels[id]
	two := s.directs[id]
	if !ok || !s.members[c.CommunityID+"/"+me] && !slices.Contains(two[:], me) || s.barred[id+"/"+me] {
		return domain.Channel{}, domain.ErrNotFound
	}
	return c, nil
}

func (s *store) Channels(ctx context.Context, me, community string) (out []domain.Channel, err error) {
	for id := range s.channels {
		if c, err := s.Channel(ctx, me, id); err == nil && c.CommunityID == community {
			out = append(out, c)
		}
	}
	return out, nil
}

// bar keeps the user out of a channel, private to them from now on.
func (s *store) bar(channel, user string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.barred = map[string]bool{channel + "/" + user: true}
}

func (s *store) Member(_ context.Context, community, user string) (domain.Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.members[community+"/"+user] {
		return domain.Member{}, domain.ErrNotFound
	}
	return domain.Member{CommunityID: community, UserID: user, Role: domain.RoleMember}, nil
}

func (s *store) Direct(_ context.Context, me, channel string) (domain.Direct, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if two, ok := s.directs[channel]; ok && slices.Contains(two[:], me) {
		return domain.Direct{ChannelID: channel, Friends: !s.apart}, nil
	}
	return domain.Direct{}, domain.ErrNotFound
}

func (s *store) Directs(ctx context.Context, me string) (out []domain.Direct, err error) {
	for channel := range s.directs {
		if d, err := s.Direct(ctx, me, channel); err == nil {
			out = append(out, d)
		}
	}
	return append(out, domain.Direct{UserID: "pal"}), nil // a friend with no conversation yet
}

func (s *store) unfriend() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.apart = true
}

func (s *store) kick(community, user string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.members, community+"/"+user)
}

// events records what the members would be told.
type events struct {
	mu    sync.Mutex
	state []domain.Participant
	left  []string
	rings []string
	// missed are the calls missed, as rings.
	missed []string
}

func (e *events) Events() Events {
	return Events{
		State: func(p domain.Participant) {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.state = append(e.state, p)
		},
		Left: func(_, channel, user string) {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.left = append(e.left, channel+"/"+user)
		},
		Ring: func(p domain.Participant) {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.rings = append(e.rings, p.ChannelID+"/"+p.UserID)
		},
		Missed: func(p domain.Participant) {
			e.mu.Lock()
			defer e.mu.Unlock()
			e.missed = append(e.missed, p.ChannelID+"/"+p.UserID)
		},
	}
}

func (e *events) last() domain.Participant {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state[len(e.state)-1]
}

func (e *events) lefts() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.left...)
}

func (e *events) misses() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.missed...)
}
