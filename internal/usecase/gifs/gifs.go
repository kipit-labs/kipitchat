// Package gifs holds the rules of the GIF picker: who may search the provider and fetch its GIFs, how often, and
// which GIFs a message may hold. Without a provider (no key), GIFs are off.
package gifs

import (
	"context"
	"io"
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
)

// slug is what a provider's GIF slug looks like: anything else isn't asked for.
var slug = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Service runs the GIFs' rules for the signed-in user, me in every call.
type Service struct {
	provider domain.GIFProvider
	searches *limit.Limiter
	files    *limit.Limiter
	// streams holds a token for each file streaming.
	streams chan struct{}
}

// NewService is the GIFs through provider: off when nil.
func NewService(provider domain.GIFProvider) *Service {
	return &Service{provider: provider, searches: limit.New(searches, time.Minute), files: limit.New(files, time.Minute),
		streams: make(chan struct{}, MaxStreams)}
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
	return s.provider.Search(ctx, q, page)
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
		err = ErrInvalid
	}
	return g, err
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
		return m, err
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
