// Package voice holds the rules of voice channels: who may join one (those in the channel, 25 at a time), one
// call per person, mute and deafen, and who is talking. The SFU forwards the audio; this keeps who is where, in
// memory only, and drops someone from the SFU the moment they lose the right to be there. Two friends call each other in
// their private conversation's own channel: who joins it empty rings the other, until they answer, decline or let it ring.
package voice

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/directs"
	"github.com/kipit-labs/kipitchat/internal/usecase/limit"
)

const (
	// MaxParticipants is how many people a voice channel holds.
	MaxParticipants = 25
	// joinsPerMinute is how many times a person may join in a minute: each join opens a peer connection.
	joinsPerMinute = 10
	// ringFor is how long a call rings before it ends unanswered.
	ringFor = 45 * time.Second
)

var (
	ErrFull = domain.Coded(domain.ErrConflict, "voice_channel_full", "this voice channel is full")
	// ErrMoved ends a call its person joined again elsewhere: another tab, or another channel.
	ErrMoved = domain.Coded(domain.ErrConflict, "voice_moved", "you joined voice somewhere else")
	// ErrDeclined and ErrNoAnswer end a call the other person didn't take.
	ErrDeclined = domain.Coded(domain.ErrConflict, "voice_declined", "the call was declined")
	ErrNoAnswer = domain.Coded(domain.ErrConflict, "voice_no_answer", "no one answered")
)

// Client is the socket a call signals through, one per tab.
type Client struct {
	// ID is the socket's, unique: signalling names no peer, so a socket only ever reaches its own.
	ID, User, Name, Picture, AvatarID string
	// Offer sends the SFU's offer to the socket.
	Offer func(sdp string)
	// Ended tells the socket its call ended without it asking: why, as a coded error.
	Ended func(err error)
	// ScreenOffer and ScreenEnded are the same for its screen n, shared or watched; one watched may end for no fault, err
	// nil: it isn't shared anymore.
	ScreenOffer func(n int, sdp string)
	ScreenEnded func(n int, err error)
}

// Events tell those in a voice channel, online, what changes in it, and a conversation's two in its call.
type Events struct {
	// State is someone joining, or their mute, deafen or talking changing.
	State func(p domain.Participant)
	// Left is someone leaving, for whatever reason.
	Left func(communityID, channelID, userID string)
	// Ring is p starting to call the other person of their conversation.
	Ring func(p domain.Participant)
	// Missed is p's call, which rang the other person, ending without a word from them.
	Missed func(p domain.Participant)
}

// call is a client in a voice channel.
type call struct {
	c Client
	// peer is the SFU's id for this join: a late word from the SFU about an earlier one is ignored.
	peer   string
	p      domain.Participant
	joined time.Time
	// share and watch are the screens it shares and watches.
	share, watch screen
}

// Service keeps the calls.
type Service struct {
	sfu         domain.SFU
	channels    domain.ChannelRepository
	communities *communities.Service
	directs     *directs.Service
	events      Events
	joins       *limit.Limiter
	screens     *limit.Limiter
	maxScreens  int

	// mu makes joins and drops one at a time: a kick racing a join waits for it, then drops it.
	mu    sync.Mutex
	calls map[string]*call // by client id
	// told are the events of what was done under mu, told once it is unlocked (see unlock).
	told []func()
	// telling keeps the events in the order they happened, without holding mu while the members are read.
	telling sync.Mutex
}

// NewService has at most maxScreens screens shared at once on the server; 0, none may be.
func NewService(sfu domain.SFU, channels domain.ChannelRepository, c *communities.Service, d *directs.Service, maxScreens int, ev Events) *Service {
	return &Service{sfu: sfu, channels: channels, communities: c, directs: d, events: ev, joins: limit.New(joinsPerMinute, time.Minute),
		screens: limit.New(screensPerMinute, time.Minute), maxScreens: maxScreens,
		calls: map[string]*call{}}
}

// Join puts c's person in the voice channel, leaving the call they were in (on this client or another), and has the
// SFU offer. Not found for a channel that isn't a voice channel they are in, nor a private conversation of
// theirs, whose call they join while friends: alone in it, they ring the other person.
func (s *Service) Join(ctx context.Context, c Client, channelID string) error {
	if err := s.joins.Take(c.User); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.unlock()
	ch, err := s.channels.Channel(ctx, c.User, channelID)
	if err != nil {
		return err
	}
	if err := s.mayJoin(ctx, c.User, ch); err != nil {
		return err
	}
	n := 0
	var rung *call
	for _, k := range s.calls {
		if k.p.ChannelID == channelID && k.p.UserID != c.User {
			n++
			if k.p.Ringing {
				rung = k
			}
		}
	}
	if n >= MaxParticipants {
		return ErrFull
	}
	for _, k := range s.calls {
		if k.p.UserID == c.User && k.p.ChannelID == channelID {
			k.p.Ringing = false // the same call, which goes on: not missed
		}
		if k.c.ID == c.ID {
			s.drop(k, nil) // joined again from the same tab: it knows
		} else if k.p.UserID == c.User {
			s.drop(k, ErrMoved)
		}
	}
	k := &call{c: c, peer: ids.New(), joined: time.Now(),
		p: domain.Participant{CommunityID: ch.CommunityID, ChannelID: channelID, UserID: c.User, Name: c.Name, Picture: c.Picture, AvatarID: c.AvatarID,
			Ringing: ch.CommunityID == "" && n == 0}}
	if err := s.sfu.Join(channelID, k.peer, c.User, domain.PeerEvents{
		Offer:   c.Offer,
		Talking: func(on bool) { s.talking(c.ID, k.peer, on) },
		Ended:   func(err error) { s.ended(c.ID, k.peer, err) },
	}); err != nil {
		return err
	}
	s.calls[c.ID] = k
	s.state(k.p)
	if rung != nil {
		rung.p.Ringing = false
		s.state(rung.p)
	}
	if k.p.Ringing {
		p := k.p
		s.told = append(s.told, func() { s.events.Ring(p) })
		time.AfterFunc(ringFor, func() { s.unanswered(c.ID, k.peer) })
	}
	return nil
}

// mayJoin is nil when the user, in ch, may join its call.
func (s *Service) mayJoin(ctx context.Context, user string, ch domain.Channel) error {
	if ch.CommunityID == "" {
		return s.directs.Write(ctx, user, ch.ID)
	}
	if ch.Kind != domain.ChannelVoice {
		return domain.ErrNotFound
	}
	return nil
}

// unanswered ends the client's call if it rings still.
func (s *Service) unanswered(clientID, peer string) {
	s.mu.Lock()
	defer s.unlock()
	if k := s.current(clientID, peer); k != nil && k.p.Ringing {
		s.drop(k, ErrNoAnswer)
	}
}

// Decline ends the call ringing me in the conversation, if there is one still.
func (s *Service) Decline(ctx context.Context, me, channelID string) error {
	if _, err := s.directs.Get(ctx, me, channelID); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.unlock()
	for _, k := range s.calls {
		if k.p.ChannelID == channelID && k.p.Ringing && k.p.UserID != me {
			s.drop(k, ErrDeclined)
		}
	}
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
	s.unshare(k)
	s.unwatch(k)
	delete(s.calls, k.c.ID)
	s.sfu.Leave(k.peer)
	p, c := k.p, k.c
	s.told = append(s.told, func() {
		s.events.Left(p.CommunityID, p.ChannelID, p.UserID)
		if err != nil {
			c.Ended(err)
		}
	})
	// ErrNotFound: they are friends no more, or an account went.
	if p.Ringing && !errors.Is(err, ErrDeclined) && !errors.Is(err, domain.ErrNotFound) {
		s.told = append(s.told, func() { s.events.Missed(p) })
	}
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

// DropUnfriended ends the calls of the users' private conversations with someone who is no friend anymore.
func (s *Service) DropUnfriended(ctx context.Context, userIDs ...string) {
	s.dropWhere(func(p domain.Participant) bool {
		return p.CommunityID == "" && slices.Contains(userIDs, p.UserID) && s.directs.Write(ctx, p.UserID, p.ChannelID) != nil
	})
}

// DropBarred ends the user's call when it is in a channel they are no longer in: taken out of a private one, or no longer
// an admin.
func (s *Service) DropBarred(ctx context.Context, userID string) {
	s.dropWhere(func(p domain.Participant) bool {
		if p.UserID != userID {
			return false
		}
		_, err := s.channels.Channel(ctx, userID, p.ChannelID)
		return err != nil
	})
}

// DropChannel ends the calls in a channel deleted.
func (s *Service) DropChannel(channelID string) {
	s.dropWhere(func(p domain.Participant) bool { return p.ChannelID == channelID })
}

// DropCommunity ends the calls in a community deleted.
func (s *Service) DropCommunity(communityID string) {
	s.dropWhere(func(p domain.Participant) bool { return p.CommunityID == communityID })
}

// Participants are who is in the community's voice channels I'm in, for its members, by channel then the order they joined.
func (s *Service) Participants(ctx context.Context, me, communityID string) ([]domain.Participant, error) {
	if _, err := s.communities.Member(ctx, me, communityID); err != nil {
		return nil, err
	}
	chs, err := s.channels.Channels(ctx, me, communityID)
	if err != nil {
		return nil, err
	}
	return s.where(func(p domain.Participant) bool {
		return slices.ContainsFunc(chs, func(c domain.Channel) bool { return c.ID == p.ChannelID })
	}), nil
}

// Directs are who is in the calls of my private conversations, me included, in the same order.
func (s *Service) Directs(ctx context.Context, me string) ([]domain.Participant, error) {
	ds, err := s.directs.List(ctx, me)
	if err != nil {
		return nil, err
	}
	mine := map[string]bool{}
	for _, d := range ds {
		mine[d.ChannelID] = true
	}
	return s.where(func(p domain.Participant) bool { return p.CommunityID == "" && mine[p.ChannelID] }), nil
}

// where are the participants matching, by channel then the order they joined.
func (s *Service) where(match func(domain.Participant) bool) []domain.Participant {
	s.mu.Lock()
	var ks []call
	for _, k := range s.calls {
		if match(k.p) {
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
	return out
}

// Calls is how many calls are open.
func (s *Service) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}
