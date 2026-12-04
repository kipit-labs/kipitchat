package sqlite

import (
	"context"
	"strings"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
)

func (s *Store) CreateSession(ctx context.Context, sess accounts.Session) error {
	row := sessionRow{ID: sess.ID, TokenHash: sess.TokenHash, UserID: sess.UserID, UserAgent: sess.UserAgent, IP: sess.IP,
		CreatedAt: stamp(sess.CreatedAt), LastUsedAt: stamp(sess.LastUsedAt), ExpiresAt: stamp(sess.ExpiresAt),
		AMR: strings.Join(sess.AMR, " "), MFAAt: tsp(sess.MFAAt), IDToken: sess.IDToken, SID: sess.SID, Admin: sess.Admin}
	_, err := s.db.NewInsert().Model(&row).Exec(ctx)
	return mapErr(err)
}

func (s *Store) GetSession(ctx context.Context, tokenHash string) (accounts.Session, error) {
	var r sessionRow
	err := s.db.NewSelect().Model(&r).Where("token_hash = ? AND expires_at > ?", tokenHash, now()).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) TouchSession(ctx context.Context, tokenHash string, at time.Time, ip string) error {
	return affected(s.db.NewUpdate().Model((*sessionRow)(nil)).Set("last_used_at = ?, ip = ?", stamp(at), ip).
		Where("token_hash = ?", tokenHash).Exec(ctx))
}

func (s *Store) ListSessions(ctx context.Context, userID string) ([]accounts.Session, error) {
	var rows []sessionRow
	err := s.db.NewSelect().Model(&rows).Where("user_id = ? AND expires_at > ?", userID, now()).
		Order("last_used_at DESC", "id DESC").Scan(ctx)
	out := make([]accounts.Session, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.NewDelete().Model((*sessionRow)(nil)).Where("token_hash = ?", tokenHash).Exec(ctx)
	return mapErr(err)
}

func (s *Store) ExpireSession(ctx context.Context, tokenHash string) error {
	return s.DeleteSession(ctx, tokenHash)
}

func (s *Store) DeleteSessionByID(ctx context.Context, userID, id string) error {
	return affected(s.db.NewDelete().Model((*sessionRow)(nil)).Where("user_id = ? AND id = ?", userID, id).Exec(ctx))
}

func (s *Store) DeleteUserSessions(ctx context.Context, userID, keepTokenHash string) error {
	_, err := s.db.NewDelete().Model((*sessionRow)(nil)).Where("user_id = ? AND token_hash != ?", userID, keepTokenHash).Exec(ctx)
	return mapErr(err)
}

func (s *Store) DeleteExpiredSessions(ctx context.Context) error {
	_, err := s.db.NewDelete().Model((*sessionRow)(nil)).Where("expires_at <= ?", now()).Exec(ctx)
	return mapErr(err)
}

func (s *Store) SetSessionConfirmed(ctx context.Context, tokenHash string, at time.Time) error {
	return affected(s.db.NewUpdate().Model((*sessionRow)(nil)).Set("confirmed_at = ?", stamp(at)).
		Where("token_hash = ?", tokenHash).Exec(ctx))
}

func (s *Store) SetSessionMFA(ctx context.Context, tokenHash string, amr []string, at time.Time) error {
	return affected(s.db.NewUpdate().Model((*sessionRow)(nil)).Set("amr = ?, mfa_at = ?", strings.Join(amr, " "), stamp(at)).
		Where("token_hash = ?", tokenHash).Exec(ctx))
}
