package sqlite

import (
	"context"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

var _ domain.ReadRepository = (*Store)(nil)

type unreadRow struct {
	CommunityID string
	ChannelID   string
	LastReadID  string
	Unread      bool
	Mentions    int
	Notify      string
}

// unreads selects the member ?'s unreads, one row per text channel of their communities and private conversation: one
// query, each channel's answer an index range (messages_channel, the mentions' key). In a conversation every message of
// the other's counts as a mention. Those of someone the member blocked count for nothing.
var unreads = `SELECT coalesce(ch.community_id, '') AS community_id, ch.id AS channel_id, coalesce(rs.last_read_id, '') AS last_read_id,
	EXISTS (SELECT 1 FROM messages AS m WHERE m.channel_id = ch.id AND m.id > coalesce(rs.last_read_id, '')
		AND m.deleted_at IS NULL AND m.author_id != mb.user_id AND ` + notBlockedBy("mb.user_id", "m.author_id") + `) AS unread,
	CASE WHEN ch.community_id IS NULL THEN (SELECT count(*) FROM messages AS m WHERE m.channel_id = ch.id
		AND m.id > coalesce(rs.last_read_id, '') AND m.deleted_at IS NULL AND m.author_id != mb.user_id
		AND ` + notBlockedBy("mb.user_id", "m.author_id") + `)
	ELSE (SELECT count(*) FROM mentions AS mn JOIN messages AS m ON m.id = mn.message_id WHERE mn.user_id = mb.user_id AND mn.channel_id = ch.id
		AND mn.message_id > coalesce(rs.last_read_id, '')
		AND ` + notBlockedBy("mb.user_id", "m.author_id") + `) END AS mentions,
	coalesce(np.level, '') AS notify
	FROM channel_members AS mb JOIN channels AS ch ON ch.id = mb.channel_id AND ch.kind = 'text'
	LEFT JOIN read_states AS rs ON rs.user_id = mb.user_id AND rs.channel_id = ch.id
	LEFT JOIN notify_prefs AS np ON np.user_id = mb.user_id AND np.channel_id = ch.id
	WHERE mb.user_id = ?`

func (r unreadRow) domain() domain.Unread {
	return domain.Unread{CommunityID: r.CommunityID, ChannelID: r.ChannelID, LastReadID: r.LastReadID, Unread: r.Unread,
		Mentions: r.Mentions, Notify: domain.NotifyLevel(r.Notify)}
}

func (s *Store) Unreads(ctx context.Context, userID string) ([]domain.Unread, error) {
	var rows []unreadRow
	if err := s.db.NewRaw(unreads+" ORDER BY mb.joined_at, ch.community_id, ch.position, ch.id", userID).Scan(ctx, &rows); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Unread, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) Unread(ctx context.Context, userID, channelID string) (domain.Unread, error) {
	var r unreadRow
	err := s.db.NewRaw(unreads+" AND ch.id = ?", userID, channelID).Scan(ctx, &r)
	return r.domain(), mapErr(err)
}

// markRead moves user ?'s read state in the channel of message ? (alias msg) to it, forward only.
var markRead = `INSERT INTO read_states (user_id, channel_id, last_read_id) SELECT ?, msg.channel_id, msg.id
	FROM messages AS msg WHERE msg.id = ? AND msg.channel_id = ? AND ` + memberOfChannel + `
	ON CONFLICT (user_id, channel_id) DO UPDATE SET last_read_id = excluded.last_read_id
	WHERE excluded.last_read_id > read_states.last_read_id`

// memberOfChannel is the condition that user ? is in channel ?.
var memberOfChannel = memberOf("")

func (s *Store) MarkRead(ctx context.Context, userID, channelID, messageID string) error {
	res, err := s.db.ExecContext(ctx, markRead, userID, messageID, channelID, userID, channelID)
	if err != nil {
		return mapErr(err)
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	// Nothing changed: an older message, or none the user may read.
	var ok bool
	err = s.db.NewRaw("SELECT EXISTS (SELECT 1 FROM messages AS msg WHERE msg.id = ? AND msg.channel_id = ? AND "+memberOfChannel+")",
		messageID, channelID, userID, channelID).Scan(ctx, &ok)
	if err == nil && !ok {
		err = domain.ErrNotFound
	}
	return mapErr(err)
}

// readOwn moves the author's read state in the channel to their message, in the transaction saving it: what one writes
// is read, and what came before. Not by a call of theirs missed, which is saved whatever they look at.
func readOwn(ctx context.Context, tx bun.Tx, m domain.Message) error {
	if m.MissedCall {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO read_states (user_id, channel_id, last_read_id) VALUES (?, ?, ?)
		ON CONFLICT (user_id, channel_id) DO UPDATE SET last_read_id = excluded.last_read_id
		WHERE excluded.last_read_id > read_states.last_read_id`, m.AuthorID, m.ChannelID, m.ID)
	return mapErr(err)
}

func (s *Store) SetChannelNotify(ctx context.Context, userID, channelID string, level domain.NotifyLevel) error {
	var ok bool
	if err := s.db.NewRaw("SELECT "+memberOfChannel, userID, channelID).Scan(ctx, &ok); err != nil {
		return mapErr(err)
	} else if !ok {
		return domain.ErrNotFound
	}
	if level == "" {
		_, err := s.db.ExecContext(ctx, "DELETE FROM notify_prefs WHERE user_id = ? AND channel_id = ?", userID, channelID)
		return mapErr(err)
	}
	// The membership checked again in the write: a kick meanwhile forgets the level (forgetIn), it doesn't come back.
	_, err := s.db.ExecContext(ctx, `INSERT INTO notify_prefs (user_id, channel_id, level) SELECT ?, ?, ? WHERE `+memberOfChannel+`
		ON CONFLICT (user_id, channel_id) DO UPDATE SET level = excluded.level`, userID, channelID, level, userID, channelID)
	return mapErr(err)
}

func (s *Store) SetCommunityNotify(ctx context.Context, communityID, userID string, level domain.NotifyLevel) error {
	return affected(s.db.NewUpdate().Model((*memberRow)(nil)).Set("notify = ?", level).
		Where("community_id = ? AND user_id = ?", communityID, userID).Exec(ctx))
}
