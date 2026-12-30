package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

var _ domain.PushRepository = (*Store)(nil)

type pushRow struct {
	bun.BaseModel `bun:"table:push_subscriptions,alias:ps"`

	ID        string `bun:"id,pk"`
	UserID    string
	SessionID string
	Name      string
	Endpoint  string
	P256dh    string `bun:"p256dh"`
	Auth      string
	CreatedAt time.Time
}

func (r pushRow) domain() domain.PushSubscription {
	return domain.PushSubscription{ID: r.ID, UserID: r.UserID, SessionID: r.SessionID, Name: r.Name, Endpoint: r.Endpoint, P256dh: r.P256dh,
		Auth: r.Auth, CreatedAt: r.CreatedAt}
}

// liveSession is the condition that subscription ps's session se, joined on ps.session_id, still lasts, as the
// accounts module takes it: not expired (at the first ?), used since the idle limit (the second), and signed in at the
// provider when the third is true (local sign-in off: the module refuses the others).
const liveSession = `se.id = ps.session_id AND se.user_id = ps.user_id AND se.expires_at > ? AND se.last_used_at > ?
	AND (NOT ? OR ' ' || se.amr || ' ' LIKE '% ext %')`

// live are liveSession's arguments now.
func live(externalOnly bool) []any {
	t := now()
	return []any{t, t.Add(-accounts.IdleTTL), externalOnly}
}

// ListPushSubscriptions are the user's browsers whose session still lasts: those that get pushes. One subscribed
// under a session that ended is left out until the browser subscribes again, signed in anew.
func (s *Store) ListPushSubscriptions(ctx context.Context, userID string, externalOnly bool) ([]domain.PushSubscription, error) {
	var rows []pushRow
	if err := s.db.NewSelect().Model(&rows).Join("JOIN sessions AS se ON "+liveSession, live(externalOnly)...).Where("ps.user_id = ?", userID).
		Order("ps.created_at", "ps.id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.PushSubscription, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) SavePushSubscription(ctx context.Context, p domain.PushSubscription, keep int) error {
	r := pushRow{ID: ids.New(), UserID: p.UserID, SessionID: p.SessionID, Name: p.Name, Endpoint: p.Endpoint, P256dh: p.P256dh, Auth: p.Auth,
		CreatedAt: now()}
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(&r).On("CONFLICT (endpoint) DO UPDATE").
			Set("user_id = EXCLUDED.user_id, session_id = EXCLUDED.session_id, name = EXCLUDED.name, p256dh = EXCLUDED.p256dh").
			Set("auth = EXCLUDED.auth, created_at = EXCLUDED.created_at").Exec(ctx); err != nil {
			return foreignKey(err)
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE user_id = ? AND id NOT IN
			(SELECT id FROM push_subscriptions WHERE user_id = ? ORDER BY created_at DESC, id DESC LIMIT ?)`, p.UserID, p.UserID, keep)
		return mapErr(err)
	})
}

func (s *Store) DeletePushSubscription(ctx context.Context, userID, endpoint string) error {
	_, err := s.db.NewDelete().Model((*pushRow)(nil)).Where("user_id = ? AND endpoint = ?", userID, endpoint).Exec(ctx)
	return mapErr(err)
}

func (s *Store) DeletePushEndpoint(ctx context.Context, endpoint string) error {
	_, err := s.db.NewDelete().Model((*pushRow)(nil)).Where("endpoint = ?", endpoint).Exec(ctx)
	return mapErr(err)
}

type pushTargetRow struct {
	pushRow
	Language string
}

// pushMessage reads message ? as its pushes show it, the start of its body only: the excerpt needs no more.
const pushMessage = `SELECT coalesce(c.id, '') AS community_id, coalesce(c.name, '') AS community_name, ch.id AS channel_id, ch.name AS channel_name,
	coalesce(au.name, '') AS author_name,
	CASE WHEN msg.gif IS NULL THEN substr(msg.body, 1, 400) ELSE 'GIF' END AS body, msg.picture IS NOT NULL AS picture,
	coalesce(msg.file ->> 'name', '') AS file, msg.missed_call
	FROM messages AS msg
	JOIN channels AS ch ON ch.id = msg.channel_id
	LEFT JOIN communities AS c ON c.id = ch.community_id
	LEFT JOIN users AS au ON au.id = msg.author_id
	WHERE msg.id = ? AND msg.deleted_at IS NULL`

// pushTargets reads, for channel ? and its message ?, the browsers it pushes to: membership, bans, blocks of its author,
// sessions and levels as they are now.
var pushTargets = `SELECT ps.*, u.language
	FROM messages AS msg
	JOIN channel_members AS mb ON mb.channel_id = ? AND mb.user_id != msg.author_id
	JOIN users AS u ON u.id = mb.user_id AND u.banned_at IS NULL AND u.kipitid_banned = 0
	JOIN push_subscriptions AS ps ON ps.user_id = mb.user_id
	JOIN sessions AS se ON ` + liveSession + `
	LEFT JOIN notify_prefs AS np ON np.user_id = mb.user_id AND np.channel_id = msg.channel_id
	WHERE msg.id = ? AND msg.deleted_at IS NULL AND ` + notBlockedBy("mb.user_id", "msg.author_id") + ` AND (coalesce(np.level, mb.notify) = 'all' OR coalesce(np.level, mb.notify) = 'mentions'
		AND EXISTS (SELECT 1 FROM mentions AS mn WHERE mn.message_id = msg.id AND mn.user_id = mb.user_id))
	ORDER BY ps.user_id, ps.created_at, ps.id`

// PushTargets reads the message once and shares it among its targets: a long body isn't copied for each browser.
func (s *Store) PushTargets(ctx context.Context, messageID string, externalOnly bool) ([]domain.PushTarget, error) {
	var m domain.PushTarget
	if err := s.db.NewRaw(pushMessage, messageID).Scan(ctx, &m.CommunityID, &m.CommunityName, &m.ChannelID, &m.ChannelName, &m.AuthorName,
		&m.Body, &m.Picture, &m.File, &m.MissedCall); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil // deleted, or never was
		}
		return nil, mapErr(err)
	}
	var rows []pushTargetRow
	if err := s.db.NewRaw(pushTargets, slices.Concat([]any{m.ChannelID}, live(externalOnly), []any{messageID})...).Scan(ctx, &rows); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.PushTarget, len(rows))
	for i, r := range rows {
		out[i] = m
		out[i].Subscription, out[i].Language = r.domain(), r.Language
	}
	return out, nil
}

// callTargets reads the browsers of the other person than its caller in a conversation, as pushTargets does: none once either blocked the other.
var callTargets = `SELECT ps.*, u.language, coalesce(au.name, '') AS author_name
	FROM channel_members AS mb
	JOIN users AS u ON u.id = mb.user_id AND u.banned_at IS NULL AND u.kipitid_banned = 0
	JOIN push_subscriptions AS ps ON ps.user_id = mb.user_id
	JOIN sessions AS se ON ` + liveSession + `
	LEFT JOIN users AS au ON au.id = ?
	LEFT JOIN notify_prefs AS np ON np.user_id = mb.user_id AND np.channel_id = mb.channel_id
	WHERE mb.channel_id = ? AND mb.user_id != ? AND coalesce(np.level, mb.notify) = 'all'
		AND ` + notBlockedBy("mb.user_id", "au.id") + ` AND ` + notBlockedBy("au.id", "mb.user_id") + `
	ORDER BY ps.created_at, ps.id`

func (s *Store) CallTargets(ctx context.Context, channelID, callerID string, externalOnly bool) ([]domain.PushTarget, error) {
	var rows []struct {
		pushTargetRow
		AuthorName string
	}
	if err := s.db.NewRaw(callTargets, slices.Concat(live(externalOnly), []any{callerID, channelID, callerID})...).Scan(ctx, &rows); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.PushTarget, len(rows))
	for i, r := range rows {
		out[i] = domain.PushTarget{Subscription: r.domain(), Language: r.Language, ChannelID: channelID, AuthorName: r.AuthorName, Call: true}
	}
	return out, nil
}
