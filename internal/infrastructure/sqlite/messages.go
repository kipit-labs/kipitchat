package sqlite

import (
	"context"
	"encoding/json"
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
		ColumnExpr("msg.*, ch.community_id, coalesce(u.name, '') AS author_name, coalesce(u.picture, '') AS author_picture, coalesce(u.avatar_id, '') AS author_avatar_id").
		ColumnExpr("r.author_id AS reply_author_id, coalesce(ru.name, '') AS reply_author_name, coalesce(ru.picture, '') AS reply_author_picture, coalesce(ru.avatar_id, '') AS reply_author_avatar_id").
		ColumnExpr("coalesce(substr(r.body, 1, ?), '') AS reply_body, r.deleted_at IS NOT NULL AS reply_deleted", replyPreview).
		ColumnExpr("r.gif IS NOT NULL AS reply_gif, r.picture IS NOT NULL AS reply_has_picture, coalesce(r.file ->> 'name', '') AS reply_file").
		ColumnExpr("coalesce(r.missed_call, 0) AS reply_missed_call").
		ColumnExpr("coalesce(pv.preview, '') AS preview").
		ColumnExpr(reactionsOf).
		Join("JOIN channels AS ch ON ch.id = msg.channel_id").
		Join("LEFT JOIN users AS u ON u.id = msg.author_id").
		Join("LEFT JOIN previews AS pv ON pv.message_id = msg.id").
		Join("LEFT JOIN messages AS r ON r.id = msg.reply_to").
		Join("LEFT JOIN users AS ru ON ru.id = r.author_id")
}

func (s *Store) CreateMessage(ctx context.Context, m domain.Message, mentioned []string) (got []string, err error) {
	row := messageRow{ID: m.ID, ChannelID: m.ChannelID, AuthorID: m.AuthorID, Nonce: m.Nonce, Body: m.Body, MissedCall: m.MissedCall, CreatedAt: now()}
	if m.GIF != nil {
		b, err := json.Marshal(m.GIF)
		if err != nil {
			return nil, err
		}
		row.GIF = string(b)
	}
	if m.Picture != nil {
		b, err := json.Marshal(m.Picture)
		if err != nil {
			return nil, err
		}
		row.Picture = string(b)
	}
	if m.File != nil {
		b, err := json.Marshal(m.File)
		if err != nil {
			return nil, err
		}
		row.File = string(b)
	}
	if m.ReplyTo != nil {
		row.ReplyTo = m.ReplyTo.ID
	}
	err = s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
			return foreignKey(err)
		}
		var in bool // still: a file may take minutes to come
		if err := tx.NewRaw("SELECT "+memberOf(""), m.AuthorID, m.ChannelID).Scan(ctx, &in); err != nil {
			return mapErr(err)
		} else if !in {
			return domain.ErrNotFound
		}
		if m.Picture != nil || m.File != nil {
			if err := affected(tx.ExecContext(ctx, "DELETE FROM loose_pictures WHERE id = ?", m.ID)); err != nil {
				return err
			}
		}
		if err := readOwn(ctx, tx, m); err != nil {
			return err
		}
		got, err = mention(ctx, tx, m.ChannelID, m.ID, mentioned)
		return err
	})
	return got, err
}

// mention has the message mention users, those still in its channel who didn't block its author, and returns who it newly mentions.
func mention(ctx context.Context, tx bun.Tx, channelID, messageID string, users []string) ([]string, error) {
	var got []string
	if len(users) == 0 {
		return got, nil
	}
	err := tx.NewRaw(`INSERT INTO mentions (user_id, channel_id, message_id)
		SELECT mb.user_id, mb.channel_id, msg.id FROM channel_members AS mb, messages AS msg
		WHERE msg.id = ? AND mb.channel_id = ? AND mb.user_id IN (?) AND `+notBlockedBy("mb.user_id", "msg.author_id")+` ON CONFLICT DO NOTHING RETURNING user_id`, messageID, channelID, bun.List(users)).
		Scan(ctx, &got)
	return got, mapErr(err)
}

// unmention takes the message's mentions of anyone not in keep away, and returns whose.
func unmention(ctx context.Context, tx bun.Tx, messageID string, keep []string) ([]string, error) {
	var gone []string
	q := "DELETE FROM mentions WHERE message_id = ? RETURNING user_id"
	args := []any{messageID}
	if len(keep) > 0 {
		q = "DELETE FROM mentions WHERE message_id = ? AND user_id NOT IN (?) RETURNING user_id"
		args = append(args, bun.List(keep))
	}
	err := tx.NewRaw(q, args...).Scan(ctx, &gone)
	return gone, mapErr(err)
}

func (s *Store) Message(ctx context.Context, me, channelID, id string) (domain.Message, error) {
	var r messageRow
	err := s.messages(&r).Where("msg.id = ? AND msg.channel_id = ?", id, channelID).Where(memberOf(""), me, channelID).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) SavedMessage(ctx context.Context, channelID, id string) (domain.Message, error) {
	var r messageRow
	err := s.messages(&r).Where("msg.id = ? AND msg.channel_id = ? AND msg.deleted_at IS NULL", id, channelID).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) MessageByNonce(ctx context.Context, authorID, channelID, nonce string) (domain.Message, error) {
	var r messageRow
	err := s.messages(&r).Where("msg.author_id = ? AND msg.channel_id = ? AND msg.nonce = ?", authorID, channelID, nonce).
		Where(memberOf(""), authorID, channelID).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) Messages(ctx context.Context, me, channelID, before, after string, limit int) ([]domain.Message, error) {
	var rows []messageRow
	q := s.messages(&rows).Where("msg.channel_id = ? AND msg.deleted_at IS NULL", channelID).Where(memberOf(""), me, channelID).Limit(limit)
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

// memberOf is the condition that user ? is in channel ?; extra narrows it on their channel_members row (alias a). Every
// read of that view names its channel or its person as a value: joined on a column instead, SQLite reads it whole.
func memberOf(extra string) string {
	return "EXISTS (SELECT 1 FROM channel_members AS a WHERE a.user_id = ? AND a.channel_id = ?" + extra + ")"
}

// EditMessage checks who edits inside the write: by must be its author and a member still, whatever the use case read.
// Its mentions become mentioned, in the same transaction.
func (s *Store) EditMessage(ctx context.Context, channelID, id, by, body string, mentioned []string) (added, removed []string, err error) {
	err = s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewUpdate().Model((*messageRow)(nil)).Set("body = ?, edited_at = ?", body, now()).
			Where("msg.id = ? AND msg.channel_id = ? AND msg.deleted_at IS NULL AND msg.author_id = ?", id, channelID, by).
			Where(memberOf(""), by, channelID).Exec(ctx)); err != nil {
			return err
		}
		if removed, err = unmention(ctx, tx, id, mentioned); err != nil {
			return err
		}
		added, err = mention(ctx, tx, channelID, id, mentioned)
		return err
	})
	return added, removed, err
}

// DeleteMessage checks who deletes inside the write: by must be a member still, and its author or an admin. Its mentions
// go with it.
func (s *Store) DeleteMessage(ctx context.Context, channelID, id, by string) (removed []string, err error) {
	err = s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewUpdate().Model((*messageRow)(nil)).Set("body = '', gif = NULL, picture = NULL, file = NULL, missed_call = 0, deleted_at = ?", now()).
			Where("msg.id = ? AND msg.channel_id = ? AND msg.deleted_at IS NULL", id, channelID).
			Where(memberOf(" AND (a.role IN ('owner', 'admin') OR a.user_id = msg.author_id)"), by, channelID).Exec(ctx)); err != nil {
			return err
		}
		removed, err = unmention(ctx, tx, id, nil)
		return err
	})
	return removed, err
}

// eraseMessagesOf empties the user's messages and forgets they wrote them, in the transaction deleting their account,
// which messages.author_id refuses otherwise.
func eraseMessagesOf(ctx context.Context, tx bun.Tx, userID string) error {
	_, err := tx.NewUpdate().Model((*messageRow)(nil)).Set("body = '', gif = NULL, picture = NULL, file = NULL, missed_call = 0, author_id = NULL, deleted_at = coalesce(deleted_at, ?)", now()).
		Where("author_id = ?", userID).Exec(ctx)
	return mapErr(err)
}

// roomIDs selects who is in community ?, or in channel ?.
const roomIDs = `SELECT user_id FROM members WHERE community_id = ?
	UNION ALL SELECT mb.user_id FROM channel_members AS mb WHERE mb.channel_id = ?`

// RoomIDs are the user ids of the community's members, or of those in the channel.
func (s *Store) RoomIDs(ctx context.Context, room string) ([]string, error) {
	var ids []string
	err := s.db.NewRaw(roomIDs, room, room).Scan(ctx, &ids)
	return ids, mapErr(err)
}
