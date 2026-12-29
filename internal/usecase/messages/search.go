package messages

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// MaxSearch is the longest search, in characters.
	MaxSearch = 100
	// SearchPage is how many messages a page of a search holds.
	SearchPage = 25
	// searches per minute a person, pages included.
	searches = 30
)

var ErrInvalidSearch = domain.Coded(domain.ErrInvalid, "invalid_search", "a search is a word or more, 100 characters at most")

// Search is a page of the messages of room, a community or private conversation of mine, that have the words of q,
// newest first, those before the message before. Those of people I blocked are there, as in History: the app folds them.
func (s *Service) Search(ctx context.Context, me, room, q, before string) ([]domain.Message, error) {
	_, err := s.communities.Member(ctx, me, room)
	if domain.IsKind(err, domain.ErrNotFound) {
		_, err = s.directs.Get(ctx, me, room)
	}
	if err != nil {
		return nil, err
	}
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }
	if utf8.RuneCountInString(q) > MaxSearch || !strings.ContainsFunc(q, word) {
		return nil, ErrInvalidSearch
	}
	if err := s.searches.Take(me); err != nil {
		return nil, err
	}
	return s.repo.SearchMessages(ctx, me, room, q, before, SearchPage)
}
