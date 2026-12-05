// Package voice holds the rules of voice channels: who may join one (its community's members, 25 at a time), one
// call per person, mute and deafen, and who is talking. The SFU forwards the audio; this keeps who is where, in
// memory only, and drops someone from the SFU the moment they lose the right to be there.
package voice

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/limit"
)

const (
	// MaxParticipants is how many people a voice channel holds.
	MaxParticipants = 25
	// joinsPerMinute is how many times a person may join in a minute: each join opens a peer connection.
	joinsPerMinute = 10
)

var (
	ErrFull = domain.Coded(domain.ErrConflict, "voice_channel_full", "this voice channel is full")
	// ErrMoved ends a call its person joined again elsewhere: another tab, or another channel.
	ErrMoved = domain.Coded(domain.ErrConflict, "voice_moved", "you joined voice somewhere else")
)

// Client is the socket a call signals through, one per tab.
type Client struct {
	// ID is the socket's, unique: signalling names no peer, so a socket only ever reaches its own.
	ID, User, Name string
	// Offer sends the SFU's offer to the socket.
	Offer func(sdp string)
	// Ended tells the socket its call ended without it asking: why, as a coded error.
	Ended func(err error)
}

// Events tell a community's members online what changes in its voice channels.
type Events struct {
	// State is someone joining, or their mute, deafen or talking changing.
	State func(p domain.Participant)
	// Left is someone leaving, for whatever reason.
	Left func(communityID, channelID, userID string)
}

// call is a client in a voice channel.
type call struct {
	c Client
	// peer is the SFU's id for this join: a late word from the SFU about an earlier one is ignored.
	peer   string
	p      domain.Participant
	joined time.Time
}

// Service keeps the calls.
type Service struct {
	sfu         domain.SFU
	channels    domain.ChannelRepository
	communities *communities.Service
	events      Events
	joins       *limit.Limiter

	// mu makes joins and drops one at a time: a kick racing a join waits for it, then drops it.
	mu    sync.Mutex
	calls map[string]*call // by client id
	// told are the events of what was done under mu, told once it is unlocked (see unlock).
	told []func()
	// telling keeps the events in the order they happened, without holding mu while the members are read.
	telling sync.Mutex
}

func NewService(sfu domain.SFU, channels domain.ChannelRepository, c *communities.Service, ev Events) *Service {
	return &Service{sfu: sfu, channels: channels, communities: c, events: ev, joins: limit.New(joinsPerMinute, time.Minute),
		calls: map[string]*call{}}
}

// Join puts c's person in the voice channel, leaving the call they were in (on this client or another), and has the
// SFU offer. Not found for a channel that isn't a voice channel of a community they are in.
func (s *Service) Join(ctx context.Context, c Client, channelID string) error {
	if err := s.joins.Take(c.User); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.unlock()
	ch, err := s.channels.Channel(ctx, channelID)
	if err != nil {
		return err
	}
	if ch.Kind != domain.ChannelVoice {
		return domain.ErrNotFound
	}
	if _, err := s.communities.Member(ctx, c.User, ch.CommunityID); err != nil {
		return err
	}
	n := 0
	for _, k := range s.calls {
		if k.p.ChannelID == channelID && k.p.UserID != c.User {
			n++
		}
	}
	if n >= MaxParticipants {
		return ErrFull
	}
	for _, k := range s.calls {
		if k.c.ID == c.ID {
			s.drop(k, nil) // joined again from the same tab: it knows
		} else if k.p.UserID == c.User {
			s.drop(k, ErrMoved)
		}
	}
	k := &call{c: c, peer: ids.New(), joined: time.Now(),
		p: domain.Participant{CommunityID: ch.CommunityID, ChannelID: channelID, UserID: c.User, Name: c.Name}}
	if err := s.sfu.Join(channelID, k.peer, c.User, domain.PeerEvents{
		Offer:   c.Offer,
		Talking: func(on bool) { s.talking(c.ID, k.peer, on) },
		Ended:   func(err error) { s.ended(c.ID, k.peer, err) },
	}); err != nil {
		return err
	}
	s.calls[c.ID] = k
	s.state(k.p)
	return nil
}

// unlock unlocks mu, then tells the events of what was done under it: publishing reads each community's members, so
// it waits for no one holding mu (a speaker's talking, a join's offer). telling, taken before mu is let go, keeps them
// in order.
func (s *Service) unlock() {
	told := s.told
	s.told = nil
	s.telling.Lock()
	defer s.telling.Unlock()
	s.mu.Unlock()
	for _, f := range told {
		f()
	}
}

// state tells the members p's state, once mu is unlocked. Under mu.
func (s *Service) state(p domain.Participant) {
	s.told = append(s.told, func() { s.events.State(p) })
}

// drop ends k, telling its client why when err isn't nil. Under mu.
func (s *Service) drop(k *call, err error) {
	delete(s.calls, k.c.ID)
	s.sfu.Leave(k.peer)
	p, c := k.p, k.c
	s.told = append(s.told, func() {
		s.events.Left(p.CommunityID, p.ChannelID, p.UserID)
		if err != nil {
			c.Ended(err)
		}
	})
}

// current is the client's call, if the SFU's peer is still its own.
func (s *Service) current(clientID, peer string) *call {
	if k := s.calls[clientID]; k != nil && (peer == "" || k.peer == peer) {
		return k
	}
	return nil
}

func (s *Service) ended(clientID, peer string, err error) {
	s.mu.Lock()
	defer s.unlock()
	if k := s.current(clientID, peer); k != nil {
		s.drop(k, err)
	}
}

func (s *Service) talking(clientID, peer string, on bool) {
	s.mu.Lock()
	defer s.unlock()
	if k := s.current(clientID, peer); k != nil && k.p.Talking != on {
		k.p.Talking = on
		s.state(k.p)
	}
}

// peer is the SFU's id of the client's call: not found when it is in none.
func (s *Service) peer(clientID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.calls[clientID]; k != nil {
		return k.peer, nil
	}
	return "", domain.ErrNotFound
}

// Answer is the client's answer to its call's last offer.
func (s *Service) Answer(clientID, sdp string) error {
	peer, err := s.peer(clientID)
	if err != nil {
		return err
	}
	return s.sfu.Answer(peer, sdp)
}

// Candidate is a network path of the client's for its call.
func (s *Service) Candidate(clientID string, c domain.ICECandidate) error {
	peer, err := s.peer(clientID)
	if err != nil {
		return err
	}
	return s.sfu.Candidate(peer, c)
}

// Mute sets the client's call muted or deafened, which only its own client can do. Deafened is muted too: no one
// hears someone who can't hear them.
func (s *Service) Mute(clientID string, muted, deafened bool) error {
	s.mu.Lock()
	defer s.unlock()
	k := s.calls[clientID]
	if k == nil {
		return domain.ErrNotFound
	}
	if err := s.sfu.Mute(k.peer, muted || deafened, deafened); err != nil {
		return err
	}
	k.p.Muted, k.p.Deafened = muted || deafened, deafened
	if k.p.Muted {
		k.p.Talking = false
	}
	s.state(k.p)
	return nil
}

// Leave ends the client's call, if it is in one: it asked, or its socket closed.
func (s *Service) Leave(clientID string) {
	s.mu.Lock()
	defer s.unlock()
	if k := s.calls[clientID]; k != nil {
		s.drop(k, nil)
	}
}

// dropWhere ends the calls matching, telling their clients they lost access.
func (s *Service) dropWhere(match func(domain.Participant) bool) {
	s.mu.Lock()
	defer s.unlock()
	for _, k := range s.calls {
		if match(k.p) {
			s.drop(k, domain.ErrNotFound)
		}
	}
}

// DropMember ends the user's call in the community: they left it, or were kicked or banned.
func (s *Service) DropMember(communityID, userID string) {
	s.dropWhere(func(p domain.Participant) bool { return p.CommunityID == communityID && p.UserID == userID })
}

// DropUser ends the user's calls: their account went.
func (s *Service) DropUser(userID string) {
	s.dropWhere(func(p domain.Participant) bool { return p.UserID == userID })
}

// DropChannel ends the calls in a channel deleted.
func (s *Service) DropChannel(channelID string) {
	s.dropWhere(func(p domain.Participant) bool { return p.ChannelID == channelID })
}

// DropCommunity ends the calls in a community deleted.
func (s *Service) DropCommunity(communityID string) {
	s.dropWhere(func(p domain.Participant) bool { return p.CommunityID == communityID })
}

// Participants are who is in the community's voice channels, for its members, by channel then the order they joined.
func (s *Service) Participants(ctx context.Context, me, communityID string) ([]domain.Participant, error) {
	if _, err := s.communities.Member(ctx, me, communityID); err != nil {
		return nil, err
	}
	s.mu.Lock()
	var ks []call
	for _, k := range s.calls {
		if k.p.CommunityID == communityID {
			ks = append(ks, *k)
		}
	}
	s.mu.Unlock()
	slices.SortFunc(ks, func(a, b call) int {
		return cmp.Or(cmp.Compare(a.p.ChannelID, b.p.ChannelID), a.joined.Compare(b.joined))
	})
	out := make([]domain.Participant, len(ks))
	for i, k := range ks {
		out[i] = k.p
	}
	return out, nil
}

// Calls is how many calls are open.
func (s *Service) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}
