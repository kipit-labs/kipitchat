package sqlite

import (
	"context"
	"slices"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

var _ domain.MessageRepository = (*Store)(nil)

// replyPreview is how much of the body of the message replied to comes with a reply, in characters.
const replyPreview = 200

// messages selects into model the messages with their community, their author's name and the start of the message
// each replies to.
func (s *Store) messages(model any) *bun.SelectQuery {
	return s.db.NewSelect().Model(model).
		ColumnExpr("msg.*, ch.community_id, coalesce(u.name, '') AS author_name").
		ColumnExpr("r.author_id AS reply_author_id, coalesce(ru.name, '') AS reply_author_name").
		ColumnExpr("coalesce(substr(r.body, 1, ?), '') AS reply_body, r.deleted_at IS NOT NULL AS reply_deleted", replyPreview).
		Join("JOIN channels AS ch ON ch.id = msg.channel_id").
		Join("LEFT JOIN users AS u ON u.id = msg.author_id").
		Join("LEFT JOIN messages AS r ON r.id = msg.reply_to").
		Join("LEFT JOIN users AS ru ON ru.id = r.author_id")
}

func (s *Store) CreateMessage(ctx context.Context, m domain.Message) error {
	row := messageRow{ID: m.ID, ChannelID: m.ChannelID, AuthorID: m.AuthorID, Nonce: m.Nonce, Body: m.Body, CreatedAt: now()}
	if m.ReplyTo != nil {
		row.ReplyTo = m.ReplyTo.ID
	}
	_, err := s.db.NewInsert().Model(&row).Exec(ctx)
	return foreignKey(err)
}

func (s *Store) Message(ctx context.Context, channelID, id string) (domain.Message, error) {
	var r messageRow
	err := s.messages(&r).Where("msg.id = ? AND msg.channel_id = ?", id, channelID).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) MessageByNonce(ctx context.Context, authorID, nonce string) (domain.Message, error) {
	var r messageRow
	err := s.messages(&r).Where("msg.author_id = ? AND msg.nonce = ?", authorID, nonce).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) Messages(ctx context.Context, channelID, before, after string, limit int) ([]domain.Message, error) {
	var rows []messageRow
	q := s.messages(&rows).Where("msg.channel_id = ? AND msg.deleted_at IS NULL", channelID).Limit(limit)
	if after != "" {
		q = q.Where("msg.id > ?", after).Order("msg.id")
	} else {
		if before != "" {
			q = q.Where("msg.id < ?", before)
		}
		q = q.OrderExpr("msg.id DESC")
	}
	if err := q.Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	if after == "" {
		slices.Reverse(rows)
	}
	out := make([]domain.Message, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

// memberOf is the condition that user ? is a member of the community of the messages row (alias msg); extra narrows
// it on their members row (alias a).
func memberOf(extra string) string {
	return "EXISTS (SELECT 1 FROM members AS a JOIN channels AS c ON c.community_id = a.community_id " +
		"WHERE c.id = msg.channel_id AND a.user_id = ?" + extra + ")"
}

// EditMessage checks who edits inside the write: by must be its author and a member still, whatever the use case read.
func (s *Store) EditMessage(ctx context.Context, channelID, id, by, body string) error {
	return affected(s.db.NewUpdate().Model((*messageRow)(nil)).Set("body = ?, edited_at = ?", body, now()).
		Where("msg.id = ? AND msg.channel_id = ? AND msg.deleted_at IS NULL AND msg.author_id = ?", id, channelID, by).
		Where(memberOf(""), by).Exec(ctx))
}

// DeleteMessage checks who deletes inside the write: by must be a member still, and its author or an admin.
func (s *Store) DeleteMessage(ctx context.Context, channelID, id, by string) error {
	return affected(s.db.NewUpdate().Model((*messageRow)(nil)).Set("body = '', deleted_at = ?", now()).
		Where("msg.id = ? AND msg.channel_id = ? AND msg.deleted_at IS NULL", id, channelID).
		Where(memberOf(" AND (a.role IN ('owner', 'admin') OR a.user_id = msg.author_id)"), by).Exec(ctx))
}

// eraseMessagesOf empties the user's messages and forgets they wrote them, in the transaction deleting their account,
// which messages.author_id refuses otherwise.
func eraseMessagesOf(ctx context.Context, tx bun.Tx, userID string) error {
	_, err := tx.NewUpdate().Model((*messageRow)(nil)).Set("body = '', author_id = NULL, deleted_at = coalesce(deleted_at, ?)", now()).
		Where("author_id = ?", userID).Exec(ctx)
	return mapErr(err)
}

// MemberIDs are the user ids of the community's members.
func (s *Store) MemberIDs(ctx context.Context, communityID string) ([]string, error) {
	var ids []string
	err := s.db.NewSelect().Model((*memberRow)(nil)).Column("user_id").Where("community_id = ?", communityID).Scan(ctx, &ids)
	return ids, mapErr(err)
}
