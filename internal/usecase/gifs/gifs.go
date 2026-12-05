// Package gifs holds the rules of the GIF picker: who may search the provider and fetch its GIFs, how often, and
// which GIFs a message may hold. Without a provider (no key), GIFs are off.
package gifs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/limit"
)

const (
	// MaxQuery is the longest search, in characters; MaxPage the last page searched.
	MaxQuery = 100
	MaxPage  = 20
	// searches per minute a person; files (a picker page is 24, a channel shows many) per minute a person.
	searches = 30
	files    = 600
	// MaxStreams is how many files stream from the provider at once, everyone's together.
	MaxStreams = 32
)

var (
	ErrOff     = domain.Coded(domain.ErrNotFound, "gifs_off", "GIFs are off on this server")
	ErrInvalid = domain.Coded(domain.ErrInvalid, "invalid_gif", "no such GIF")
	ErrBusy    = domain.Coded(domain.ErrUnavailable, "gifs_busy", "too many GIFs on their way: try again shortly")
	ErrDown    = domain.Coded(domain.ErrUnavailable, "gifs_unavailable", "the GIF provider can't be reached")
)

// downLogEvery is how often a provider failing is logged, at most.
const downLogEvery = time.Minute

// slug is what a provider's GIF slug looks like: anything else isn't asked for.
var slug = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Service runs the GIFs' rules for the signed-in user, me in every call.
type Service struct {
	provider domain.GIFProvider
	searches *limit.Limiter
	files    *limit.Limiter
	// streams holds a token for each file streaming.
	streams chan struct{}
	log     *slog.Logger
	// Now is time.Now, for tests; logged when a failure was last logged.
	Now    func() time.Time
	mu     sync.Mutex
	logged time.Time
}

// NewService is the GIFs through provider (off when nil), its failures logged on log.
func NewService(provider domain.GIFProvider, log *slog.Logger) *Service {
	return &Service{provider: provider, searches: limit.New(searches, time.Minute), files: limit.New(files, time.Minute),
		streams: make(chan struct{}, MaxStreams), log: log, Now: time.Now}
}

// down is err from the provider as the user gets it: a GIF it hasn't, a request given up, or else ErrDown, the provider
// failing, logged as a warning at most once a minute (it may be down a while, for every request).
func (s *Service) down(err error) error {
	if err == nil || domain.IsKind(err, domain.ErrNotFound) || errors.Is(err, context.Canceled) {
		return err
	}
	s.mu.Lock()
	now := s.Now()
	log := now.Sub(s.logged) >= downLogEvery
	if log {
		s.logged = now
	}
	s.mu.Unlock()
	if log {
		s.log.Warn("the GIF provider failed (logged once a minute at most)", "err", err)
	}
	return ErrDown
}

// On says whether GIFs are on.
func (s *Service) On() bool { return s.provider != nil }

// Search is a page (from 1) of the GIFs matching q, the trending ones when q is blank: 30 searches a minute a person.
func (s *Service) Search(ctx context.Context, me, q string, page int) ([]domain.GIF, error) {
	if !s.On() {
		return nil, ErrOff
	}
	q = strings.Join(strings.Fields(q), " ")
	if utf8.RuneCountInString(q) > MaxQuery || page < 1 || page > MaxPage {
		return nil, domain.ErrInvalid
	}
	if err := s.searches.Take(me); err != nil {
		return nil, err
	}
	out, err := s.provider.Search(ctx, q, page)
	return out, s.down(err)
}

// GIF is the provider's GIF slug names, as a message of mine holds it: ErrInvalid when there is none. Each asks the
// provider, so it counts as one of my searches.
func (s *Service) GIF(ctx context.Context, me, name string) (domain.GIF, error) {
	if !s.On() {
		return domain.GIF{}, ErrOff
	}
	if !slug.MatchString(name) {
		return domain.GIF{}, ErrInvalid
	}
	if err := s.searches.Take(me); err != nil {
		return domain.GIF{}, err
	}
	g, err := s.provider.GIF(ctx, name)
	if domain.IsKind(err, domain.ErrNotFound) {
		return g, ErrInvalid
	}
	return g, s.down(err)
}

// Media streams one of a GIF's files (domain.GIFFile) from the provider: 600 a minute a person, and MaxStreams at once
// in all (ErrBusy past them), each until its Body is closed.
func (s *Service) Media(ctx context.Context, me, name, file string) (domain.GIFMedia, error) {
	if !s.On() {
		return domain.GIFMedia{}, ErrOff
	}
	if !slug.MatchString(name) || !domain.GIFFile(file) {
		return domain.GIFMedia{}, domain.ErrNotFound
	}
	if err := s.files.Take(me); err != nil {
		return domain.GIFMedia{}, err
	}
	select {
	case s.streams <- struct{}{}:
	default:
		return domain.GIFMedia{}, ErrBusy
	}
	m, err := s.provider.Media(ctx, name, file)
	if err != nil {
		<-s.streams
		return m, s.down(err)
	}
	m.Body = &stream{ReadCloser: m.Body, done: func() { <-s.streams }}
	return m, nil
}

// stream gives its token back once closed.
type stream struct {
	io.ReadCloser
	done func()
	once sync.Once
}

func (s *stream) Close() error {
	s.once.Do(s.done)
	return s.ReadCloser.Close()
}
