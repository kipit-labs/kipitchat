package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

var _ domain.DirectRepository = (*Store)(nil)

type directRow struct {
	bun.BaseModel `bun:"table:directs,alias:d"`

	ChannelID string `bun:"channel_id,pk"`
	UserA     string `bun:"user_a,nullzero"`
	UserB     string `bun:"user_b,nullzero"`
}

// seenDirect is a conversation as one of its people sees it.
type seenDirect struct {
	ChannelID     string
	UserID        string
	Name          string
	Picture       string
	AvatarID      string `bun:"avatar_id"`
	Friends       bool
	Joined        bool
	LastMessageID string
}

// seen selects the conversations of person ? (p), and their friends without one, each with the other person.
const seen = `WITH p AS (SELECT ? AS id), o AS (
		SELECT d.channel_id, CASE WHEN d.user_a = p.id THEN d.user_b ELSE d.user_a END AS user_id
		FROM directs AS d, p WHERE d.user_a = p.id OR d.user_b = p.id
	), f AS (
		SELECT CASE WHEN f.user_a = p.id THEN f.user_b ELSE f.user_a END AS user_id
		FROM friendships AS f, p WHERE (f.user_a = p.id OR f.user_b = p.id) AND f.accepted_at IS NOT NULL
	), every AS (
		SELECT * FROM o UNION ALL SELECT '', f.user_id FROM f WHERE f.user_id NOT IN (SELECT user_id FROM o WHERE user_id IS NOT NULL)
	)
	SELECT * FROM (SELECT e.channel_id, coalesce(e.user_id, '') AS user_id, coalesce(u.name, '') AS name, coalesce(u.picture, '') AS picture,
		coalesce(u.avatar_id, '') AS avatar_id,
		e.user_id IS NOT NULL AND e.user_id IN (SELECT user_id FROM f) AS friends, u.email IS NOT NULL AS joined,
		coalesce((SELECT max(m.id) FROM messages AS m WHERE m.channel_id = e.channel_id), '') AS last_message_id
	FROM every AS e LEFT JOIN users AS u ON u.id = e.user_id) AS s`

func (s *Store) Directs(ctx context.Context, userID string) ([]domain.Direct, error) {
	var rows []seenDirect
	if err := s.db.NewRaw(seen+` WHERE s.last_message_id != '' OR s.friends
		ORDER BY s.last_message_id DESC, lower(s.name), s.user_id`, userID).Scan(ctx, &rows); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Direct, len(rows))
	for i, r := range rows {
		out[i] = domain.Direct(r)
	}
	return out, nil
}

func (s *Store) Direct(ctx context.Context, userID, channelID string) (domain.Direct, error) {
	return direct(ctx, s.db, userID, "s.channel_id = ? AND s.channel_id != ''", channelID)
}

func direct(ctx context.Context, db bun.IDB, userID, where, arg string) (domain.Direct, error) {
	var r seenDirect
	err := db.NewRaw(seen+" WHERE "+where, userID, arg).Scan(ctx, &r)
	return domain.Direct(r), mapErr(err)
}

func (s *Store) OpenDirect(ctx context.Context, id, userID, other string) (domain.Direct, error) {
	var d domain.Direct
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) (err error) {
		if d, err = direct(ctx, tx, userID, "s.user_id = ? AND s.friends", other); err != nil || d.ChannelID != "" {
			return err
		}
		ch := channelRow{ID: id, Kind: string(domain.ChannelText), CreatedAt: now()}
		if _, err := tx.NewInsert().Model(&ch).Exec(ctx); err != nil {
			return mapErr(err)
		}
		a, b := pair(userID, other)
		if _, err := tx.NewInsert().Model(&directRow{ChannelID: id, UserA: a, UserB: b}).Exec(ctx); err != nil {
			return mapErr(err)
		}
		d.ChannelID = id
		return nil
	})
	return d, err
}

// dropDirects deletes the user's conversations with someone gone already, in the transaction deleting their account:
// no one is left in them. The others stay, for the other person.
func dropDirects(ctx context.Context, tx bun.Tx, userID string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM channels WHERE id IN (SELECT channel_id FROM directs
		WHERE user_a = ? AND user_b IS NULL OR user_b = ? AND user_a IS NULL)`, userID, userID)
	return mapErr(err)
}

// directsOf are the user's conversations, to give back (moveDirects) to who takes their place.
func directsOf(ctx context.Context, tx bun.Tx, userID string) ([]directRow, error) {
	var ds []directRow
	err := tx.NewSelect().Model(&ds).Where("user_a = ? OR user_b = ?", userID, userID).Scan(ctx)
	return ds, mapErr(err)
}

// moveDirects makes to one of the two of ds, conversations of from's, once from's account is deleted. The messages of one
// with someone to has a conversation with already go there: back at kipitid, an account not linked again yet had its
// person beside it, whom friends could write to.
func moveDirects(ctx context.Context, tx bun.Tx, ds []directRow, from, to string) error {
	for _, d := range ds {
		other := d.UserA
		if other == from {
			other = d.UserB
		}
		if other == to {
			continue
		}
		a, b := pair(to, other)
		var have directRow
		err := tx.NewSelect().Model(&have).Where("user_a = ? AND user_b = ?", a, b).Scan(ctx)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			_, err = tx.ExecContext(ctx, "UPDATE directs SET user_a = ?, user_b = ? WHERE channel_id = ?", a, b, d.ChannelID)
		case err == nil:
			err = mergeDirect(ctx, tx, d.ChannelID, have.ChannelID)
		}
		if err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// mergeDirect moves conversation from's messages to to, and how far they were read, then deletes from: message ids are
// in time order, so they fall in place. One whose nonce its author used in to as well gets another: nothing sends it again.
func mergeDirect(ctx context.Context, tx bun.Tx, from, to string) error {
	for _, q := range []*bun.RawQuery{
		tx.NewRaw(`UPDATE messages SET nonce = hex(randomblob(40)) WHERE channel_id = ? AND EXISTS (SELECT 1 FROM messages AS o
			WHERE o.author_id = messages.author_id AND o.channel_id = ? AND o.nonce = messages.nonce)`, from, to),
		tx.NewRaw("UPDATE messages SET channel_id = ? WHERE channel_id = ?", to, from),
		tx.NewRaw("UPDATE mentions SET channel_id = ? WHERE channel_id = ?", to, from),
		tx.NewRaw(`INSERT INTO read_states (user_id, channel_id, last_read_id) SELECT user_id, ?, last_read_id FROM read_states WHERE channel_id = ?
			ON CONFLICT (user_id, channel_id) DO UPDATE SET last_read_id = max(last_read_id, excluded.last_read_id)`, to, from),
		tx.NewRaw("DELETE FROM channels WHERE id = ?", from),
	} {
		if _, err := q.Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}
