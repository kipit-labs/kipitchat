package sqlite

import (
	"context"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

func (s *Store) CreateInvite(ctx context.Context, i accounts.Invite) (accounts.Invite, error) {
	row := inviteRow{ID: ids.New(), TokenHash: i.TokenHash, Email: i.Email, CreatedBy: i.CreatedBy, CreatedAt: now(),
		ExpiresAt: stamp(i.ExpiresAt)}
	if _, err := s.db.NewInsert().Model(&row).Exec(ctx); err != nil {
		return accounts.Invite{}, mapErr(err)
	}
	return row.domain(), nil
}

func (s *Store) ListInvites(ctx context.Context) ([]accounts.Invite, error) {
	var rows []inviteRow
	err := s.db.NewSelect().Model(&rows).Where("used_at IS NULL AND expires_at > ?", now()).Order("id DESC").Scan(ctx)
	out := make([]accounts.Invite, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

// liveInvite holds for an invites row (alias invite) that can still be accepted. Its maker is still an admin,
// unbanned: an invite is an admin's word.
const liveInvite = `invite.used_at IS NULL AND invite.expires_at > ? AND EXISTS (SELECT 1 FROM users AS c
	JOIN user_groups AS g ON g.user_id = c.id AND g.name = 'admin' WHERE c.id = invite.created_by AND c.banned_at IS NULL)`

func (s *Store) GetInvite(ctx context.Context, tokenHash string) (accounts.Invite, error) {
	var i inviteRow
	err := s.db.NewSelect().Model(&i).Where("invite.token_hash = ?", tokenHash).Where(liveInvite, now()).Scan(ctx)
	return i.domain(), mapErr(err)
}

func (s *Store) OpenInvite(ctx context.Context, id string) (bool, error) {
	res, err := s.db.NewUpdate().Table("invites").Set("opened_at = ?", now()).Where("id = ? AND opened_at IS NULL", id).Exec(ctx)
	if err != nil {
		return false, mapErr(err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// AcceptInvite links ext to the new account too, when set.
func (s *Store) AcceptInvite(ctx context.Context, tokenHash string, u domain.User) (domain.User, error) {
	return s.acceptInvite(ctx, tokenHash, u, nil)
}

// AcceptExternalInvite is AcceptInvite, ext linked to the account in the same transaction.
func (s *Store) AcceptExternalInvite(ctx context.Context, tokenHash string, u domain.User, ext accounts.ExternalIdentity) (domain.User, error) {
	return s.acceptInvite(ctx, tokenHash, u, &ext)
}

func (s *Store) acceptInvite(ctx context.Context, tokenHash string, u domain.User, ext *accounts.ExternalIdentity) (domain.User, error) {
	var created domain.User
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var i inviteRow
		res, err := tx.NewUpdate().Model(&i).Set("used_at = ?", now()).Where("token_hash = ?", tokenHash).
			Where(liveInvite, now()).Returning("*").Exec(ctx)
		if err := affected(res, err); err != nil {
			return err
		}
		u.Email, u.Groups = i.Email, nil
		if i.Emailed {
			at := now()
			u.EmailVerifiedAt = &at
		}
		if created, err = createUser(ctx, tx, u); err != nil || ext == nil {
			return err
		}
		return linkIdentity(ctx, tx, created.ID, *ext)
	})
	return created, err
}

func (s *Store) MarkInviteEmailed(ctx context.Context, id string) error {
	return affected(s.db.NewUpdate().Model((*inviteRow)(nil)).Set("emailed = 1").Where("id = ?", id).Exec(ctx))
}

func (s *Store) DeleteInvite(ctx context.Context, id string) (accounts.Invite, error) {
	var i inviteRow
	res, err := s.db.NewDelete().Model(&i).Where("id = ?", id).Returning("*").Exec(ctx)
	return i.domain(), affected(res, err)
}

func (s *Store) ReplaceReset(ctx context.Context, r accounts.PasswordReset) error {
	row := resetRow{TokenHash: r.TokenHash, UserID: r.UserID, CreatedAt: stamp(r.CreatedAt), ExpiresAt: stamp(r.ExpiresAt), Recovery: r.Recovery}
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewDelete().Model((*resetRow)(nil)).Where("user_id = ?", r.UserID).Exec(ctx); err != nil {
			return mapErr(err)
		}
		_, err := tx.NewInsert().Model(&row).Exec(ctx)
		return mapErr(err)
	})
}

func (s *Store) GetReset(ctx context.Context, userID string) (accounts.PasswordReset, error) {
	var r resetRow
	err := s.db.NewSelect().Model(&r).Where("user_id = ?", userID).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) FindReset(ctx context.Context, tokenHash string) (accounts.PasswordReset, error) {
	var r resetRow
	err := s.db.NewSelect().Model(&r).Where("token_hash = ? AND expires_at > ?", tokenHash, now()).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) ConsumeReset(ctx context.Context, tokenHash string) (accounts.PasswordReset, error) {
	var r resetRow
	res, err := s.db.NewDelete().Model(&r).Where("token_hash = ? AND expires_at > ?", tokenHash, now()).Returning("*").Exec(ctx)
	return r.domain(), affected(res, err)
}

func (s *Store) DeleteResets(ctx context.Context, userID string) error {
	_, err := s.db.NewDelete().Model((*resetRow)(nil)).Where("user_id = ?", userID).Exec(ctx)
	return mapErr(err)
}
