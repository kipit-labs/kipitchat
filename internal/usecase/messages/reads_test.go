package messages

import (
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// Members mark their text channels read; anyone else, a voice channel or a message not of the channel are not found.
func TestMarkRead(t *testing.T) {
	s, _, _ := club(t)
	u, err := s.MarkRead(ctx, "mem", "gen", "m2")
	if err != nil || u.LastReadID != "m2" {
		t.Fatalf("read = %+v, %v", u, err)
	}
	if all, err := s.Unreads(ctx, "mem"); err != nil || len(all) != 1 || all[0].LastReadID != "m2" {
		t.Errorf("unreads = %+v, %v", all, err)
	}
	for what, c := range map[string][3]string{
		"an outsider":         {"out", "gen", "m1"},
		"another community's": {"mem", "away", "m1"},
		"a voice channel":     {"mem", "voice", "m1"},
		"no such channel":     {"mem", "nope", "m1"},
		"no such message":     {"mem", "gen", "missing"},
	} {
		_, err := s.MarkRead(ctx, c[0], c[1], c[2])
		is(t, what, err, domain.ErrNotFound)
	}
}
