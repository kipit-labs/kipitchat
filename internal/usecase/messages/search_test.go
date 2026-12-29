package messages

import (
	"strings"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/usecase/limit"
)

func TestSearch(t *testing.T) {
	s, _, _ := club(t)
	for _, room := range []string{"club", "dm", "ex"} { // friends no more, what was written stays
		if ms, err := s.Search(ctx, "mem", room, "plum", "m1"); err != nil || len(ms) != 1 || ms[0].Body != "mem "+room+" plum m1 25" {
			t.Errorf("in %s: %+v, %v", room, ms, err)
		}
	}
	for _, c := range []struct{ me, room string }{{"out", "club"}, {"own", "dm"}, {"mem", "other"}, {"mem", "gen"}, {"mem", ""}} {
		_, err := s.Search(ctx, c.me, c.room, "plum", "")
		is(t, c.me+" in "+c.room, err, domain.ErrNotFound)
	}
	for _, q := range []string{"", " ", `"*`, "🎉", strings.Repeat("é", MaxSearch+1)} {
		_, err := s.Search(ctx, "mem", "club", q, "")
		is(t, "search "+q, err, ErrInvalidSearch)
	}
	for range searches - 3 {
		_, err := s.Search(ctx, "mem", "club", strings.Repeat("é", MaxSearch), "")
		is(t, "search", err, nil)
	}
	_, err := s.Search(ctx, "mem", "club", "plum", "")
	is(t, "one too many", err, limit.ErrRateLimited)
	_, err = s.Search(ctx, "own", "club", "plum", "")
	is(t, "someone else's", err, nil)
}
