package sqlite

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// The accounts module's identities: people at the sign-in provider (kipitid), linked to accounts. kipitchat has one
// provider and no table of them: any issuer is taken.

func newIdentityRow(i accounts.ExternalIdentity) identityRow {
	return identityRow{ID: ids.New(), UserID: i.UserID, Issuer: i.Issuer, Subject: i.Subject, Email: i.Email, CreatedAt: now()}
}

func (s *Store) LinkIdentity(ctx context.Context, i accounts.ExternalIdentity) (accounts.ExternalIdentity, error) {
	return insertIdentity(ctx, s.db, i)
}

func insertIdentity(ctx context.Context, db bun.IDB, i accounts.ExternalIdentity) (accounts.ExternalIdentity, error) {
	r := newIdentityRow(i)
	if _, err := db.NewInsert().Model(&r).Exec(ctx); err != nil {
		return accounts.ExternalIdentity{}, mapErr(err)
	}
	return r.domain(), nil
}

// LinkFirstIdentity is LinkIdentity refusing, in the statement itself, an account with an identity at i's issuer.
func (s *Store) LinkFirstIdentity(ctx context.Context, i accounts.ExternalIdentity) (accounts.ExternalIdentity, error) {
	return linkFirst(ctx, s.db, i)
}

// LinkOwedIdentity is LinkFirstIdentity marking the account owing kipitid a link, in one transaction.
func (s *Store) LinkOwedIdentity(ctx context.Context, i accounts.ExternalIdentity) (accounts.ExternalIdentity, error) {
	var linked accounts.ExternalIdentity
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) (err error) {
		if linked, err = linkFirst(ctx, tx, i); err != nil {
			return err
		}
		return affected(tx.NewUpdate().Model((*userRow)(nil)).Set("link_owed = 1").Where("id = ?", i.UserID).Exec(ctx))
	})
	return linked, err
}

func linkFirst(ctx context.Context, db bun.IDB, i accounts.ExternalIdentity) (accounts.ExternalIdentity, error) {
	r := newIdentityRow(i)
	res, err := db.ExecContext(ctx, `INSERT INTO identities (id, user_id, issuer, subject, email, created_at)
		SELECT ?, ?, ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM identities WHERE user_id = ? AND issuer = ?)`,
		r.ID, r.UserID, r.Issuer, r.Subject, r.Email, r.CreatedAt, r.UserID, r.Issuer)
	if err = affected(res, err); domain.IsKind(err, domain.ErrNotFound) {
		return accounts.ExternalIdentity{}, domain.ErrConflict
	}
	return r.domain(), err
}

func (s *Store) GetIdentity(ctx context.Context, issuer, subject string) (accounts.ExternalIdentity, error) {
	var r identityRow
	err := s.db.NewSelect().Model(&r).Where("issuer = ? AND subject = ?", issuer, subject).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) ListIdentities(ctx context.Context, userID string) ([]accounts.ExternalIdentity, error) {
	var rows []identityRow
	err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Order("id").Scan(ctx)
	out := make([]accounts.ExternalIdentity, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) IdentityUsed(ctx context.Context, id, email string, at time.Time) error {
	return affected(s.db.NewUpdate().Model((*identityRow)(nil)).Set("email = ?, last_used_at = ?", email, stamp(at)).
		Where("id = ?", id).Exec(ctx))
}

// signsIn holds when the account of identity row "identity" has another way in: a password, a passkey, or an
// identity at another issuer, not one kept from a kipitid the app left (?, keptIssuers).
const signsIn = `(EXISTS (SELECT 1 FROM users AS w WHERE w.id = identity.user_id AND w.password_hash != '')
	OR EXISTS (SELECT 1 FROM passkeys AS k WHERE k.user_id = identity.user_id)
	OR EXISTS (SELECT 1 FROM identities AS j WHERE j.user_id = identity.user_id AND j.issuer != identity.issuer AND j.issuer NOT LIKE ?))`

// UnlinkIdentity refuses, in the statement itself, to take the account's last way to sign in.
func (s *Store) UnlinkIdentity(ctx context.Context, userID, id string) (accounts.ExternalIdentity, error) {
	var r identityRow
	res, err := s.db.NewDelete().Model(&r).Where("id = ? AND user_id = ?", id, userID).Where(signsIn, keptIssuers).Returning("*").Exec(ctx)
	if err = affected(res, err); domain.IsKind(err, domain.ErrNotFound) {
		if n, cerr := s.db.NewSelect().Model((*identityRow)(nil)).Where("id = ? AND user_id = ?", id, userID).Count(ctx); cerr == nil && n > 0 {
			return accounts.ExternalIdentity{}, domain.ErrConflict
		}
	}
	return r.domain(), err
}

func (s *Store) CreateExternalUser(ctx context.Context, u domain.User, i accounts.ExternalIdentity) (domain.User, error) {
	var created domain.User
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) (err error) {
		u.PasswordHash, u.Groups = "", nil
		if created, err = createUser(ctx, tx, u); err != nil {
			return err
		}
		return linkIdentity(ctx, tx, created.ID, i)
	})
	return created, err
}

// linkIdentity links i to user id; tx is the caller's transaction, which an error rolls back.
func linkIdentity(ctx context.Context, tx bun.Tx, id string, i accounts.ExternalIdentity) error {
	i.UserID = id
	_, err := insertIdentity(ctx, tx, i)
	return err
}

// SetProviderAdmin gives or takes the admin rows the home provider made (by_provider), with no last-admin condition;
// an admin of kipitchat's own stays one, and kipitchat's.
func (s *Store) SetProviderAdmin(ctx context.Context, id string, admin bool) error {
	q := s.db.NewRaw(`DELETE FROM user_groups WHERE user_id = ? AND name = ? AND by_provider = 1`, id, accounts.GroupAdmin)
	if admin {
		q = s.db.NewRaw(`INSERT INTO user_groups (user_id, name, by_provider) SELECT id, ?, 1 FROM users WHERE id = ?
			ON CONFLICT DO NOTHING`, accounts.GroupAdmin, id)
	}
	res, err := q.Exec(ctx)
	return s.unchanged(ctx, res, err, id, func(domain.User) bool { return false })
}

// JoinUser gives a person a provider's sync made, with no email, theirs; ErrConflict once they have one.
func (s *Store) JoinUser(ctx context.Context, id, email string) error {
	res, err := s.db.NewUpdate().Model((*userRow)(nil)).Set("email = ?", email).Where("u.id = ? AND u.email IS NULL", id).Exec(ctx)
	return s.unchanged(ctx, res, err, id, func(domain.User) bool { return true })
}
