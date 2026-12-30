package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/uptrace/bun"
)

// HandOver links i to account i.UserID in place of the person kipitid's sync made for i, who never signed in here, if
// any: their profile, friendships and blocks, kipitid's, and their conversations become the account's, in this transaction, so
// no later sync has to bring them back.
// The account then owes kipitid the link.
func (s *Store) HandOver(ctx context.Context, i accounts.ExternalIdentity) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		person, err := takePerson(ctx, tx, i)
		if err != nil {
			return err
		}
		q := tx.NewUpdate().Model((*userRow)(nil)).Set("link_owed = 1")
		if person != nil {
			q = q.Set("name = ?", person.Name).Set("language = ?", person.Language).
				Set("kipitid_banned = ?", person.KipitidBanned).Set("sessions_revoked_at = ?", person.SessionsRevokedAt).
				Set("picture = ?", person.Picture).Set("avatar_id = ?", person.AvatarID)
		}
		if err := affected(q.Where("id = ?", i.UserID).Exec(ctx)); err != nil {
			return err
		}
		_, err = linkFirst(ctx, tx, i)
		return err
	})
}

// takePerson gives account i.UserID the friendships, blocks, messages, reactions and conversations of the person kipitid's sync made for i,
// who never signed in here, and deletes the person; nil when there is none.
func takePerson(ctx context.Context, tx bun.Tx, i accounts.ExternalIdentity) (*userRow, error) {
	var person userRow
	err := tx.NewSelect().Model(&person).Where("u.email IS NULL").Where(of("u.id"), i.Issuer, i.Subject).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, mapErr(err)
	}
	// The person's messages and reactions, from before they left kipitchat, are the account's now. They have no unreads nor push
	// (they left, or never signed in), but whatever they'd have goes rather than block the delete.
	if err := moveReactions(ctx, tx, person.ID, i.UserID); err != nil {
		return nil, err
	}
	if err := dropOwnRows(ctx, tx, person.ID); err != nil {
		return nil, err
	}
	if _, err := tx.NewUpdate().Model((*messageRow)(nil)).Set("author_id = ?", i.UserID).Where("author_id = ?", person.ID).
		Exec(ctx); err != nil {
		return nil, mapErr(err)
	}
	if err := moveFriendships(ctx, tx, person.ID, i.UserID); err != nil {
		return nil, err
	}
	if err := moveBlocks(ctx, tx, person.ID, i.UserID); err != nil {
		return nil, err
	}
	if err := dropDirects(ctx, tx, person.ID); err != nil {
		return nil, err
	}
	ds, err := directsOf(ctx, tx, person.ID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.NewDelete().Model((*userRow)(nil)).Where("id = ?", person.ID).Exec(ctx); err != nil {
		return nil, mapErr(err)
	}
	return &person, moveDirects(ctx, tx, ds, person.ID, i.UserID)
}

func (s *Store) OwedLinks(ctx context.Context) ([]string, error) {
	var ids []string
	err := s.db.NewSelect().Model((*userRow)(nil)).Column("id").Where("link_owed = 1 AND email IS NOT NULL").Order("id").Scan(ctx, &ids)
	return ids, mapErr(err)
}

func (s *Store) SettleLink(ctx context.Context, id string) error {
	return affected(s.db.NewUpdate().Model((*userRow)(nil)).Set("link_owed = 0").Where("id = ?", id).Exec(ctx))
}

// LeaveUser deletes the user, which every table with a user column cascades, and makes them again as kipitid's person,
// with their identity, their friendships and blocks (kipitid's), their conversations and their community bans; the communities
// they own pass on (handOnOwned) (leaving kipitchat leaves its communities, it doesn't lift a ban). Their messages are
// emptied and their mentions, read states, notify levels and push subscriptions go, as on every deletion (eraseUser):
// what they had on kipitchat goes. An account with no identity, or only one kept from a kipitid kipitchat left, is only
// deleted. One transaction reads the identities and decides, so a link at the same time can't turn a leave into a
// deletion. ErrConflict for the last admin (keepsAdmin).
func (s *Store) LeaveUser(ctx context.Context, id string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var u userRow
		if err := tx.NewSelect().Model(&u).Where("id = ?", id).Scan(ctx); err != nil {
			return mapErr(err)
		}
		// Transactions run one at a time (one connection): nothing changes the admins between this check and the delete.
		var keeps bool
		if err := tx.NewRaw("SELECT "+keepsAdmin, id).Scan(ctx, &keeps); err != nil {
			return mapErr(err)
		} else if !keeps {
			return accounts.ErrConflict
		}
		var is []identityRow
		if err := tx.NewSelect().Model(&is).Where("user_id = ? AND issuer NOT LIKE ?", id, keptIssuers).Scan(ctx); err != nil {
			return mapErr(err)
		}
		if err := handOnOwned(ctx, tx, id); err != nil {
			return err
		}
		var bans []banRow
		if err := tx.NewSelect().Model(&bans).Where("user_id = ?", id).Scan(ctx); err != nil {
			return mapErr(err)
		}
		var fs []friendshipRow
		if err := tx.NewSelect().Model(&fs).Where("? IN (user_a, user_b)", id).Scan(ctx); err != nil {
			return mapErr(err)
		}
		var bs []blockRow
		if err := tx.NewSelect().Model(&bs).Where("? IN (blocker_id, blocked_id)", id).Scan(ctx); err != nil {
			return mapErr(err)
		}
		if err := eraseUser(ctx, tx, id); err != nil {
			return err
		}
		ds, err := directsOf(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*userRow)(nil)).Where("id = ?", id).Exec(ctx); err != nil || len(is) == 0 {
			return mapErr(err)
		}
		person := userRow{ID: u.ID, Name: u.Name, Language: u.Language, CreatedAt: u.CreatedAt,
			SessionsRevokedAt: u.SessionsRevokedAt, KipitidBanned: u.KipitidBanned, Picture: u.Picture, AvatarID: u.AvatarID}
		if _, err := tx.NewInsert().Model(&person).Exec(ctx); err != nil {
			return mapErr(err)
		}
		if _, err := tx.NewInsert().Model(&is).Exec(ctx); err != nil {
			return mapErr(err)
		}
		if err := moveDirects(ctx, tx, ds, id, id); err != nil {
			return err
		}
		if len(fs) > 0 {
			if _, err := tx.NewInsert().Model(&fs).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		if len(bs) > 0 {
			if _, err := tx.NewInsert().Model(&bs).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		if len(bans) == 0 {
			return nil
		}
		_, err = tx.NewInsert().Model(&bans).Exec(ctx)
		return mapErr(err)
	})
}
