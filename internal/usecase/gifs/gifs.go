// Package gifs holds the rules of the GIF picker: who may search the provider and fetch its GIFs, how often, and
// which GIFs a message may hold. Without a provider (no key), GIFs are off.
package gifs

import (
	"context"
	"regexp"
	"strings"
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
)

var (
	ErrOff     = domain.Coded(domain.ErrNotFound, "gifs_off", "GIFs are off on this server")
	ErrInvalid = domain.Coded(domain.ErrInvalid, "invalid_gif", "no such GIF")
)

// slug is what a provider's GIF slug looks like: anything else isn't asked for.
var slug = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Service runs the GIFs' rules for the signed-in user, me in every call.
type Service struct {
	provider domain.GIFProvider
	searches *limit.Limiter
	files    *limit.Limiter
}

// NewService is the GIFs through provider: off when nil.
func NewService(provider domain.GIFProvider) *Service {
	return &Service{provider: provider, searches: limit.New(searches, time.Minute), files: limit.New(files, time.Minute)}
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

// GIF is the provider's GIF slug names, as a message holds it: ErrInvalid when there is none.
func (s *Service) GIF(ctx context.Context, name string) (domain.GIF, error) {
	if !s.On() {
		return domain.GIF{}, ErrOff
	}
	if !slug.MatchString(name) {
		return domain.GIF{}, ErrInvalid
	}
	g, err := s.provider.GIF(ctx, name)
	if domain.IsKind(err, domain.ErrNotFound) {
		err = ErrInvalid
	}
	return g, err
}

// Media streams one of a GIF's files (domain.GIFFile) from the provider: 600 a minute a person.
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
	return s.provider.Media(ctx, name, file)
}
