package voice

import (
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// screen is one a call shares or watches; the zero value is none.
type screen struct {
	// id is the SFU's, and n the client's own number for it: what the client says or hears of one it has since replaced
	// is told apart by it.
	id string
	n  int
	// of is the SFU's id of the screen this one watches.
	of string
}

// screensPerMinute is how many times a person may share or watch in a minute: each opens a connection.
const screensPerMinute = 20

var (
	ErrScreensOff  = domain.Coded(domain.ErrInvalid, "screens_off", "screens can't be shared on this server")
	ErrScreensFull = domain.Coded(domain.ErrConflict, "screens_full", "too many screens are shared on this server right now")
)

// Share has the client share its screen, its number n, with those in its call, who choose to watch; in place of the one
// it shares.
func (s *Service) Share(clientID string, n int) error {
	s.mu.Lock()
	defer s.unlock()
	k := s.calls[clientID]
	if k == nil {
		return domain.ErrNotFound
	}
	if s.maxScreens == 0 {
		return ErrScreensOff
	}
	if err := s.screens.Take(k.p.UserID); err != nil {
		return err
	}
	s.unshare(k)
	open := 0
	for _, o := range s.calls {
		if o.share.id != "" {
			open++
		}
	}
	if open >= s.maxScreens {
		return ErrScreensFull
	}
	id := ids.New()
	if err := s.sfu.Share(id, s.screenEvents(k, id, n)); err != nil {
		return err
	}
	k.share, k.p.Sharing = screen{id: id, n: n}, true
	s.state(k.p)
	return nil
}

// Watch has the client get the screen userID shares in its call, as its number n, in place of the one it watches.
func (s *Service) Watch(clientID string, n int, userID string) error {
	s.mu.Lock()
	defer s.unlock()
	k := s.calls[clientID]
	if k == nil {
		return domain.ErrNotFound
	}
	if err := s.screens.Take(k.p.UserID); err != nil {
		return err
	}
	s.unwatch(k)
	for _, o := range s.calls {
		if o != k && o.p.ChannelID == k.p.ChannelID && o.p.UserID == userID && o.share.id != "" {
			id := ids.New()
			if err := s.sfu.Watch(id, o.share.id, s.screenEvents(k, id, n)); err != nil {
				return err
			}
			k.watch = screen{id: id, n: n, of: o.share.id}
			return nil
		}
	}
	return domain.ErrNotFound
}

// screenEvents pass what the SFU says of k's screen on to its client.
func (s *Service) screenEvents(k *call, id string, n int) domain.ScreenEvents {
	c := k.c
	return domain.ScreenEvents{
		Offer: func(sdp string) { c.ScreenOffer(n, sdp) },
		Ended: func(err error) {
			s.mu.Lock()
			defer s.unlock()
			switch id { // another since, or none: its client doesn't want to hear of this one
			case k.share.id:
				s.unshare(k)
			case k.watch.id:
				s.unwatch(k)
			default:
				return
			}
			s.told = append(s.told, func() { c.ScreenEnded(n, err) })
		},
	}
}

// StopScreen ends the client's screen n, shared or watched, if it is open still.
func (s *Service) StopScreen(clientID string, n int) {
	s.mu.Lock()
	defer s.unlock()
	k := s.calls[clientID]
	if k == nil {
		return
	}
	if k.share.n == n {
		s.unshare(k)
	}
	if k.watch.n == n {
		s.unwatch(k)
	}
}

// unshare ends the screen k shares, for those who watch it too, who are told. Under mu.
func (s *Service) unshare(k *call) {
	if k.share.id == "" {
		return
	}
	s.sfu.StopScreen(k.share.id)
	for _, o := range s.calls {
		if o.watch.of == k.share.id {
			n := o.watch.n
			o.watch = screen{}
			s.told = append(s.told, func() { o.c.ScreenEnded(n, nil) })
		}
	}
	k.share, k.p.Sharing = screen{}, false
	s.state(k.p)
}

// unwatch ends the screen k watches. Under mu.
func (s *Service) unwatch(k *call) {
	if k.watch.id != "" {
		s.sfu.StopScreen(k.watch.id)
		k.watch = screen{}
	}
}

// screen is the SFU's id of the client's screen n: not found once it is no longer open.
func (s *Service) screen(clientID string, n int) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.calls[clientID]; k != nil {
		for _, sc := range []screen{k.share, k.watch} {
			if sc.id != "" && sc.n == n {
				return sc.id, nil
			}
		}
	}
	return "", domain.ErrNotFound
}

// AnswerScreen is the client's answer to the offer of its screen n.
func (s *Service) AnswerScreen(clientID string, n int, sdp string) error {
	id, err := s.screen(clientID, n)
	if err != nil {
		return err
	}
	return s.sfu.AnswerScreen(id, sdp)
}

// ScreenCandidate is a network path of the client's for its screen n.
func (s *Service) ScreenCandidate(clientID string, n int, c domain.ICECandidate) error {
	id, err := s.screen(clientID, n)
	if err != nil {
		return err
	}
	return s.sfu.ScreenCandidate(id, c)
}
