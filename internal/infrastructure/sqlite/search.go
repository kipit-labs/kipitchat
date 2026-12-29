package sqlite

import (
	"context"
	"strings"
	"unicode"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// matching is q as an FTS5 query: each word quoted, so that nothing in it is syntax, the last one maybe only begun. A
// word of two characters at least: one letter begins too many. "" when q has no word.
func matching(q string) string {
	var words []string
	for _, w := range strings.FieldsFunc(q, func(r rune) bool { return unicode.IsSpace(r) || r == 0 }) { // SQLite's strings end at a NUL
		if strings.ContainsFunc(w, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
			words = append(words, `"`+strings.ReplaceAll(w, `"`, `""`)+`"`)
		}
	}
	if len(words) == 0 {
		return ""
	}
	if last := words[len(words)-1]; len([]rune(last)) > 3 { // its quotes included
		words[len(words)-1] = last + "*"
	}
	return strings.Join(words, " ")
}

// SearchMessages walks the index from the newest and stops at limit. Who may read is checked in the same query: me is a
// member of the community room, or one of the two of the conversation room.
func (s *Store) SearchMessages(ctx context.Context, me, room, q, before string, limit int) ([]domain.Message, error) {
	match := matching(q)
	if match == "" {
		return nil, nil
	}
	// CROSS JOIN keeps the index first: SQLite doesn't reorder it.
	found := `SELECT f.rowid FROM messages_fts AS f CROSS JOIN messages AS m ON m.seq = f.rowid JOIN channels AS c ON c.id = m.channel_id
		WHERE messages_fts MATCH ? AND (c.community_id = ? AND EXISTS (SELECT 1 FROM members WHERE community_id = ? AND user_id = ?)
			OR c.id = ? AND EXISTS (SELECT 1 FROM directs WHERE channel_id = ? AND ? IN (user_a, user_b)))`
	args := []any{match, room, room, me, room, room, me}
	if before != "" {
		found += " AND f.rowid < (SELECT seq FROM messages WHERE id = ?)"
		args = append(args, before)
	}
	var rows []messageRow
	err := s.messages(&rows).Where("msg.seq IN ("+found+" ORDER BY f.rowid DESC LIMIT ?)", append(args, limit)...).
		OrderExpr("msg.seq DESC").Scan(ctx)
	out := make([]domain.Message, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}
