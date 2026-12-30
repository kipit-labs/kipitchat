package sqlite

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"
)

// leftSetting holds the issuer of the kipitid the app left (accounts.Kipitid.Leave), until it connects again.
const leftSetting = "kipitid_left"

// keptIssuers is the LIKE pattern of the issuers Leave keeps identities under: they sign no one in.
var keptIssuers = accounts.LeftIssuer("%")

// LeftKipitid is the issuer of the kipitid the app left, "" when it didn't, or connected again since.
func (s *Store) LeftKipitid(ctx context.Context) (string, error) { return s.Setting(ctx, leftSetting) }

func (s *Store) Left(ctx context.Context) (bool, error) {
	issuer, err := s.LeftKipitid(ctx)
	return issuer != "", err
}

// Leave takes the app off kipitid, as accounts.Kipitid says. Friendships and blocks stay as they are: the app's own from now on.
// Pictures go: only kipitid has them. So do the avatar ids, kipitid's.
func (s *Store) Leave(ctx context.Context, issuer, adminID string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// Written first: the transaction holds the database's write lock from here, so a server still running can't write
		// between what it reads and what it changes.
		if err := setSetting(ctx, tx, leftSetting, issuer); err != nil {
			return err
		}
		var admin userRow
		if err := tx.NewSelect().Model(&admin).Where("u.id = ? AND u.email IS NOT NULL", adminID).Scan(ctx); err != nil {
			return mapErr(err)
		}
		if admin.BannedAt != nil || admin.KipitidBanned {
			return accounts.ErrConflict
		}
		left, at := accounts.LeftIssuer(issuer), stamp(time.Now())
		if here, err := tx.NewSelect().Model((*identityRow)(nil)).Where("issuer IN (?, ?)", issuer, left).Exists(ctx); err != nil {
			return mapErr(err)
		} else if !here {
			return accounts.ErrNotOnKipitid
		}
		if err := takeBeside(ctx, tx, issuer); err != nil {
			return err
		}
		const theirs = "(SELECT user_id FROM identities WHERE issuer = ?)"
		for _, q := range []*bun.RawQuery{
			tx.NewRaw("DELETE FROM settings WHERE key = ?", cursorSetting),
			tx.NewRaw("DELETE FROM sessions WHERE user_id IN "+theirs, issuer),
			tx.NewRaw("DELETE FROM password_resets WHERE user_id IN "+theirs, issuer),
			tx.NewRaw("UPDATE users SET link_owed = 0 WHERE id IN "+theirs, issuer),
			tx.NewRaw("DELETE FROM user_groups WHERE name = ? AND (by_provider = 1 OR user_id IN (SELECT id FROM users WHERE kipitid_banned = 1))",
				accounts.GroupAdmin),
			tx.NewRaw("INSERT INTO user_groups (user_id, name) VALUES (?, ?) ON CONFLICT DO NOTHING", adminID, accounts.GroupAdmin),
			// The app's ban from now on, which its admins lift: kipitid's would hold on after them.
			tx.NewRaw("UPDATE users SET banned_at = coalesce(banned_at, ?), kipitid_banned = 0 WHERE kipitid_banned = 1", at),
			tx.NewRaw("UPDATE users SET picture = '', avatar_id = '' WHERE picture != '' OR avatar_id != ''"),
			tx.NewRaw("DELETE FROM identities WHERE issuer = ? AND (user_id IN "+theirs+
				" OR subject IN (SELECT subject FROM identities WHERE issuer = ?))", left, issuer, issuer),
			tx.NewRaw("UPDATE identities SET issuer = ? WHERE issuer = ?", left, issuer),
		} {
			if _, err := q.Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		return nil
	})
}

// takeBeside takes the people kipitid's sync made beside an account an earlier leave kept their subject for, as
// linking that account would have: after coming back, it never did.
func takeBeside(ctx context.Context, tx bun.Tx, issuer string) error {
	var kept []identityRow
	if err := tx.NewSelect().Model(&kept).Where("issuer = ?", accounts.LeftIssuer(issuer)).
		Where("subject IN (SELECT subject FROM identities WHERE issuer = ?)", issuer).Scan(ctx); err != nil {
		return mapErr(err)
	}
	for _, k := range kept {
		if _, err := takePerson(ctx, tx, accounts.ExternalIdentity{UserID: k.UserID, Issuer: issuer, Subject: k.Subject}); err != nil {
			return err
		}
	}
	return nil
}

// Rejoin gives issuer back the identities Leave kept, but for the accounts with a way in of their own since.
func (s *Store) Rejoin(ctx context.Context, issuer string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewRaw("DELETE FROM settings WHERE key = ?", leftSetting).Exec(ctx); err != nil {
			return mapErr(err)
		}
		var back []string
		// A subject issuer has already (a sign-in that raced the leave) stays kept: moving it would fail every start.
		if err := tx.NewRaw(`UPDATE identities AS i SET issuer = ? WHERE i.issuer = ?
			AND EXISTS (SELECT 1 FROM users AS u WHERE u.id = i.user_id AND u.password_hash = '')
			AND NOT EXISTS (SELECT 1 FROM passkeys AS k WHERE k.user_id = i.user_id)
			AND NOT EXISTS (SELECT 1 FROM identities AS o WHERE o.issuer = ? AND (o.subject = i.subject OR o.user_id = i.user_id))
			RETURNING user_id`, issuer, accounts.LeftIssuer(issuer), issuer).Scan(ctx, &back); err != nil {
			return mapErr(err)
		}
		if len(back) == 0 {
			return nil
		}
		_, err := tx.NewRaw("UPDATE users SET link_owed = 1 WHERE email IS NOT NULL AND id IN (?)", bun.List(back)).Exec(ctx)
		return mapErr(err)
	})
}

// synced runs write, one of kipitid's sync, in a transaction, unless the app left kipitid: a server still running would
// bring everyone back as new people. ErrLeftKipitid then.
func (s *Store) synced(ctx context.Context, write func(ctx context.Context, tx bun.Tx) error) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		left, err := tx.NewSelect().Table("settings").Where("key = ?", leftSetting).Exists(ctx)
		if err != nil {
			return mapErr(err)
		}
		if left {
			return accounts.ErrLeftKipitid
		}
		return write(ctx, tx)
	})
}

// SyncedFriendships is the store as the social.Repo of kipitid's sync.
type SyncedFriendships struct{ *Store }

func (s SyncedFriendships) CreateFriendship(ctx context.Context, f social.Friendship) error {
	return s.synced(ctx, func(ctx context.Context, tx bun.Tx) error { return createFriendship(ctx, tx, f) })
}

func (s SyncedFriendships) AcceptFriendship(ctx context.Context, requesterID, addresseeID string, at time.Time) error {
	return s.synced(ctx, func(ctx context.Context, tx bun.Tx) error {
		return acceptFriendship(ctx, tx, requesterID, addresseeID, at)
	})
}

func (s SyncedFriendships) DeleteFriendship(ctx context.Context, a, b string) error {
	return s.synced(ctx, func(ctx context.Context, tx bun.Tx) error { return deleteFriendship(ctx, tx, a, b) })
}

func (s SyncedFriendships) CreateBlock(ctx context.Context, b social.Block) error {
	return s.synced(ctx, func(ctx context.Context, tx bun.Tx) error { return createBlock(ctx, tx, b) })
}

func (s SyncedFriendships) DeleteBlock(ctx context.Context, blockerID, blockedID string) error {
	return s.synced(ctx, func(ctx context.Context, tx bun.Tx) error { return deleteBlock(ctx, tx, blockerID, blockedID) })
}
