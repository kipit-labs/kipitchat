package sqlite

import (
	"cmp"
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

// The accounts module's storage of accounts, and kipitchat's own profile on them.

// CountUsers counts the accounts on kipitchat: not the people a provider's sync made who never signed in here.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	n, err := s.db.NewSelect().Model((*userRow)(nil)).Where("email IS NOT NULL").Count(ctx)
	return n, mapErr(err)
}

func (s *Store) CreateUser(ctx context.Context, u domain.User) (domain.User, error) {
	var created domain.User
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) (err error) {
		created, err = createUser(ctx, tx, u)
		return err
	})
	return created, err
}

// createUser inserts u and its groups; tx is the caller's transaction.
func createUser(ctx context.Context, tx bun.Tx, u domain.User) (domain.User, error) {
	if u.ID == "" { // else the ID a passkey made for the account holds
		u.ID = ids.New()
	}
	u.CreatedAt = now()
	if u.Groups == nil {
		u.Groups = []string{}
	}
	if u.Username != "" {
		if err := claimUsername(ctx, tx, u.ID, u.Username); err != nil {
			return domain.User{}, err
		}
	}
	row := newUserRow(u)
	if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
		return domain.User{}, mapErr(err)
	}
	for _, g := range u.Groups {
		if _, err := tx.NewInsert().Model(&groupRow{UserID: u.ID, Name: g}).Exec(ctx); err != nil {
			return domain.User{}, mapErr(err)
		}
	}
	return u, nil
}

// users selects into model with the groups of each user, and whether they have a second factor.
func (s *Store) users(model any) *bun.SelectQuery {
	return s.db.NewSelect().Model(model).ColumnExpr("?TableColumns").
		ColumnExpr("(u.totp_secret != '' OR EXISTS (SELECT 1 FROM passkeys WHERE user_id = u.id)) AS mfa").
		Relation("Groups", func(q *bun.SelectQuery) *bun.SelectQuery { return q.Order("g.name") })
}

func (s *Store) GetUser(ctx context.Context, id string) (domain.User, error) {
	var u userRow
	err := s.users(&u).Where("u.id = ?", id).Scan(ctx)
	return u.domain(), mapErr(err)
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	var u userRow
	err := s.users(&u).Where("u.email = ?", email).Scan(ctx)
	return u.domain(), mapErr(err)
}

// ListUsers lists the accounts, and the people kipitid's sync made who never signed in here only once kipitchat left
// kipitid: they need a password link then.
func (s *Store) ListUsers(ctx context.Context) ([]domain.User, error) {
	var rows []userRow
	// The audit log keeps the email, not the account: audit_events_email_kind_at serves the lookup.
	q := s.users(&rows).ColumnExpr("(SELECT max(at) FROM audit_events WHERE email = u.email AND kind IN (?)) AS last_sign_in_at",
		bun.List(accounts.SignInKinds))
	if err := q.Where("u.email IS NOT NULL OR EXISTS (SELECT 1 FROM settings WHERE key = ?)", leftSetting).OrderExpr("lower(u.name), u.id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.User, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) UpdateProfile(ctx context.Context, u domain.User) error {
	row := newUserRow(u)
	return affected(s.db.NewUpdate().Model(&row).Column("name", "language").WherePK().Exec(ctx))
}

func (s *Store) SetUsername(ctx context.Context, id, name string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := claimUsername(ctx, tx, id, name); err != nil {
			return err
		}
		return affected(tx.NewUpdate().Model((*userRow)(nil)).Set("username = ?", name).Where("id = ?", id).Exec(ctx))
	})
}

// claimUsername writes name down as user id's in usernames, for good; ErrUsernameTaken when it is another account's,
// even a deleted one.
func claimUsername(ctx context.Context, tx bun.Tx, id, name string) error {
	res, err := tx.NewRaw(`INSERT INTO usernames (name, user_id, claimed_at) VALUES (?, ?, ?)
		ON CONFLICT (name) DO UPDATE SET claimed_at = excluded.claimed_at WHERE user_id = excluded.user_id`,
		name, id, now()).Exec(ctx)
	if err != nil {
		return mapErr(err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return cmp.Or(err, error(accounts.ErrUsernameTaken))
	}
	return nil
}

func (s *Store) UpdatePassword(ctx context.Context, id, hash string) error {
	return affected(s.db.NewUpdate().Model((*userRow)(nil)).Set("password_hash = ?", hash).Where("id = ?", id).Exec(ctx))
}

// SetEmail changes the account's email and drops its reset links, sent to the old one; ErrConflict when it is taken.
func (s *Store) SetEmail(ctx context.Context, id, email string, verifiedAt *time.Time) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewUpdate().Model((*userRow)(nil)).Set("email = ?, email_verified_at = ?", email, tsp(verifiedAt)).
			Where("id = ?", id).Exec(ctx)); err != nil {
			return err
		}
		_, err := tx.NewDelete().Model((*resetRow)(nil)).Where("user_id = ?", id).Exec(ctx)
		return mapErr(err)
	})
}

// keepsAdmin holds when taking user ? out of the admins leaves one: one of kipitchat's own admins needs another own
// one left (kipitid can take its admins away at any time), one kipitid made (by_provider) any other admin. It is the
// condition inside the statement that takes them out, so it holds whatever runs at the same time.
const keepsAdmin = `NOT EXISTS (SELECT 1 FROM user_groups AS g WHERE g.user_id = ? AND g.name = 'admin'
	AND NOT EXISTS (SELECT 1 FROM user_groups AS o WHERE o.name = 'admin' AND o.user_id != g.user_id
		AND (g.by_provider = 1 OR o.by_provider = 0)))`

// SetGroup adds user id to group or takes them out; added, an admin kipitid made becomes one of kipitchat's own.
// ErrConflict when that would make a banned account a member, or leave no admin (keepsAdmin).
func (s *Store) SetGroup(ctx context.Context, id, group string, member bool) error {
	if member {
		res, err := s.db.NewRaw(`INSERT INTO user_groups (user_id, name) SELECT u.id, ? FROM users AS u
			WHERE u.id = ? AND u.banned_at IS NULL ON CONFLICT DO UPDATE SET by_provider = 0`, group, id).Exec(ctx)
		return s.unchanged(ctx, res, err, id, func(u domain.User) bool { return u.BannedAt != nil })
	}
	res, err := s.db.NewRaw(`DELETE FROM user_groups WHERE user_id = ? AND name = ? AND (name != 'admin' OR `+keepsAdmin+`)`,
		id, group, id).Exec(ctx)
	return s.unchanged(ctx, res, err, id, func(u domain.User) bool { return slices.Contains(u.Groups, group) })
}

// SetBan bans user id at at with reason, or lifts the ban for a nil at. ErrConflict to ban an admin.
func (s *Store) SetBan(ctx context.Context, id string, at *time.Time, reason string) error {
	q := s.db.NewUpdate().Model((*userRow)(nil)).Where("u.id = ?", id)
	if at == nil {
		return affected(q.Set("banned_at = NULL, ban_reason = ''").Exec(ctx))
	}
	res, err := q.Set("banned_at = ?, ban_reason = ?", stamp(*at), reason).
		Where("NOT EXISTS (SELECT 1 FROM user_groups WHERE user_id = u.id AND name = 'admin')").Exec(ctx)
	return s.unchanged(ctx, res, err, id, func(domain.User) bool { return true })
}

// DeleteUser removes the account and everything of it: every table with a user column cascades, the communities it
// owns pass on (handOnOwned), its messages are emptied and its unreads and push go (eraseUser). ErrConflict for the
// last admin (keepsAdmin).
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	var res sql.Result
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := handOnOwned(ctx, tx, id); err != nil {
			return err
		}
		if err := eraseUser(ctx, tx, id); err != nil {
			return err
		}
		var err error
		if res, err = tx.NewDelete().Model((*userRow)(nil)).Where("u.id = ?", id).Where(keepsAdmin, id).Exec(ctx); err != nil {
			return mapErr(err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return cmpErr(err, errUnchanged) // rolls the hand-on back
		}
		return nil
	})
	if errors.Is(err, errUnchanged) {
		return s.unchanged(ctx, res, nil, id, func(domain.User) bool { return true })
	}
	return err
}

// errUnchanged rolls back a transaction whose conditional write touched no row, for unchanged to tell why after it.
var errUnchanged = errors.New("unchanged")

// unchanged tells why a conditional write on user id touched no row: ErrNotFound without the user, ErrConflict when
// refused says the condition refused it, nil when there was nothing to do.
func (s *Store) unchanged(ctx context.Context, res sql.Result, err error, id string, refused func(domain.User) bool) error {
	if err != nil {
		return mapErr(err)
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	u, err := s.GetUser(ctx, id)
	switch {
	case err != nil:
		return err
	case refused(u):
		return domain.ErrConflict
	}
	return nil
}
