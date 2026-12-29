package voice

import (
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// Side is which of a call's screens is meant: the one its person shares, or the one they watch.
type Side string

const (
	Shared  Side = "share"
	Watched Side = "watch"
)

// screensPerMinute is how many times a person may share or watch in a minute: each opens a connection.
const screensPerMinute = 20

var (
	ErrScreensOff  = domain.Coded(domain.ErrInvalid, "screens_off", "screens can't be shared on this server")
	ErrScreensFull = domain.Coded(domain.ErrConflict, "screens_full", "too many screens are shared on this server right now")
)

// Share has the client share its screen with those in its call, who choose to watch; in place of the one it shares.
func (s *Service) Share(clientID string) error {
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
	n := 0
	for _, o := range s.calls {
		if o.share != "" {
			n++
		}
	}
	if n >= s.maxScreens {
		return ErrScreensFull
	}
	id := ids.New()
	if err := s.sfu.Share(id, s.screenEvents(k, Shared, id)); err != nil {
		return err
	}
	k.share, k.p.Sharing = id, true
	s.state(k.p)
	return nil
}

// Watch has the client get the screen userID shares in its call, in place of the one it watches.
func (s *Service) Watch(clientID, userID string) error {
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
		if o != k && o.p.ChannelID == k.p.ChannelID && o.p.UserID == userID && o.share != "" {
			id := ids.New()
			if err := s.sfu.Watch(id, o.share, s.screenEvents(k, Watched, id)); err != nil {
				return err
			}
			k.watch, k.watched = id, o.share
			return nil
		}
	}
	return domain.ErrNotFound
}

// screenEvents pass what the SFU says of k's screen on to its client.
func (s *Service) screenEvents(k *call, side Side, id string) domain.ScreenEvents {
	c := k.c
	return domain.ScreenEvents{
		Offer: func(sdp string) { c.ScreenOffer(side, sdp) },
		Ended: func(err error) {
			s.mu.Lock()
			defer s.unlock()
			switch id { // another since, or none: its client doesn't want to hear of this one
			case k.share:
				s.unshare(k)
			case k.watch:
				s.unwatch(k)
			default:
				return
			}
			s.told = append(s.told, func() { c.ScreenEnded(side, err) })
		},
	}
}

// StopScreen ends the screen the client shares, or watches, if there is one.
func (s *Service) StopScreen(clientID string, side Side) {
	s.mu.Lock()
	defer s.unlock()
	k := s.calls[clientID]
	if k == nil {
		return
	}
	if side == Shared {
		s.unshare(k)
	} else {
		s.unwatch(k)
	}
}

// unshare ends the screen k shares, for those who watch it too, who are told. Under mu.
func (s *Service) unshare(k *call) {
	if k.share == "" {
		return
	}
	s.sfu.StopScreen(k.share)
	for _, o := range s.calls {
		if o.watched == k.share {
			o.watch, o.watched = "", ""
			s.told = append(s.told, func() { o.c.ScreenEnded(Watched, nil) })
		}
	}
	k.share, k.p.Sharing = "", false
	s.state(k.p)
}

// unwatch ends the screen k watches. Under mu.
func (s *Service) unwatch(k *call) {
	if k.watch != "" {
		s.sfu.StopScreen(k.watch)
		k.watch, k.watched = "", ""
	}
}

// screen is the SFU's id of the screen the client shares, or watches: not found when there is none.
func (s *Service) screen(clientID string, side Side) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.calls[clientID]; k != nil {
		if side == Shared && k.share != "" {
			return k.share, nil
		}
		if side == Watched && k.watch != "" {
			return k.watch, nil
		}
	}
	return "", domain.ErrNotFound
}

// AnswerScreen is the client's answer to the offer of the screen it shares, or watches.
func (s *Service) AnswerScreen(clientID string, side Side, sdp string) error {
	id, err := s.screen(clientID, side)
	if err != nil {
		return err
	}
	return s.sfu.AnswerScreen(id, sdp)
}

// ScreenCandidate is a network path of the client's for the screen it shares, or watches.
func (s *Service) ScreenCandidate(clientID string, side Side, c domain.ICECandidate) error {
	id, err := s.screen(clientID, side)
	if err != nil {
		return err
	}
	return s.sfu.ScreenCandidate(id, c)
}
