package sqlite

import (
	"context"
	"errors"

	"github.com/uptrace/bun"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

var (
	_ domain.CommunityRepository = (*Store)(nil)
	_ domain.ChannelRepository   = (*Store)(nil)
)

// CreateCommunity saves c, its owner as a member and its first channel in one transaction.
func (s *Store) CreateCommunity(ctx context.Context, c domain.Community, first domain.Channel) error {
	at := now()
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(&communityRow{ID: c.ID, Name: c.Name, OwnerID: c.OwnerID, CreatedAt: at}).Exec(ctx); err != nil {
			return mapErr(err)
		}
		m := memberRow{CommunityID: c.ID, UserID: c.OwnerID, Role: string(domain.RoleOwner), JoinedAt: at}
		if _, err := tx.NewInsert().Model(&m).Exec(ctx); err != nil {
			return mapErr(err)
		}
		ch := channelRow{ID: first.ID, CommunityID: c.ID, Kind: string(first.Kind), Name: first.Name, CreatedAt: at}
		_, err := tx.NewInsert().Model(&ch).Exec(ctx)
		return mapErr(err)
	})
}

func (s *Store) Communities(ctx context.Context, userID string) ([]domain.Community, error) {
	var rows []communityRow
	err := s.db.NewSelect().Model(&rows).ColumnExpr("c.*, m.role").Join("JOIN members AS m ON m.community_id = c.id").
		Where("m.user_id = ?", userID).Order("m.joined_at", "c.id").Scan(ctx)
	out := make([]domain.Community, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) Community(ctx context.Context, id string) (domain.Community, error) {
	var r communityRow
	err := s.db.NewSelect().Model(&r).Where("c.id = ?", id).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) RenameCommunity(ctx context.Context, id, name string) error {
	return affected(s.db.NewUpdate().Model((*communityRow)(nil)).Set("name = ?", name).Where("id = ?", id).Exec(ctx))
}

// DeleteCommunity deletes it, and with it, by cascade, its members, bans, invites and channels.
func (s *Store) DeleteCommunity(ctx context.Context, id string) error {
	return affected(s.db.NewDelete().Model((*communityRow)(nil)).Where("id = ?", id).Exec(ctx))
}

// members selects into model the members with their names, the owner first, then the admins, then by name.
func (s *Store) members(model any) *bun.SelectQuery {
	return s.db.NewSelect().Model(model).ColumnExpr("m.*, u.name").Join("JOIN users AS u ON u.id = m.user_id").
		OrderExpr("CASE m.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, lower(u.name), m.user_id")
}

func (s *Store) Member(ctx context.Context, communityID, userID string) (domain.Member, error) {
	var r memberRow
	err := s.members(&r).Where("m.community_id = ? AND m.user_id = ?", communityID, userID).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) Members(ctx context.Context, communityID string) ([]domain.Member, error) {
	var rows []memberRow
	err := s.members(&rows).Where("m.community_id = ?", communityID).Scan(ctx)
	out := make([]domain.Member, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) CountMembers(ctx context.Context, communityID string) (int, error) {
	n, err := s.db.NewSelect().Model((*memberRow)(nil)).Where("community_id = ?", communityID).Count(ctx)
	return n, mapErr(err)
}

// notOwner keeps a statement on members off the owner, whatever the use case read before.
const notOwner = "role != 'owner'"

// RemoveMember takes a member other than the owner out, and their invites with them.
func (s *Store) RemoveMember(ctx context.Context, communityID, userID string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewDelete().Model((*memberRow)(nil)).Where("community_id = ? AND user_id = ?", communityID, userID).
			Where(notOwner).Exec(ctx)); err != nil {
			return err
		}
		return revokeInvitesOf(ctx, tx, communityID, userID)
	})
}

// SetRole gives admin or member; "owner" is HandOn's. A member no longer an admin loses their invites.
func (s *Store) SetRole(ctx context.Context, communityID, userID string, role domain.Role) error {
	if role == domain.RoleOwner {
		return domain.ErrInvalid
	}
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewUpdate().Model((*memberRow)(nil)).Set("role = ?", role).
			Where("community_id = ? AND user_id = ?", communityID, userID).Where(notOwner).Exec(ctx)); err != nil || role != domain.RoleMember {
			return err
		}
		return revokeInvitesOf(ctx, tx, communityID, userID)
	})
}

// revokeInvitesOf revokes the user's invites to the community: an invite is an admin's word, and dies with their
// admin role, for good (made an admin again, they make new ones). Deleting the user deletes them.
func revokeInvitesOf(ctx context.Context, tx bun.Tx, communityID, userID string) error {
	_, err := tx.NewUpdate().Model((*communityInviteRow)(nil)).Set("revoked_at = ?", now()).
		Where("community_id = ? AND created_by = ? AND revoked_at IS NULL", communityID, userID).Exec(ctx)
	return mapErr(err)
}

// HandOn makes the member to the owner and the owner from an admin: ErrNotFound unless from is the owner and to a
// member.
func (s *Store) HandOn(ctx context.Context, communityID, from, to string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error { return handOn(ctx, tx, communityID, from, to) })
}

func handOn(ctx context.Context, tx bun.Tx, communityID, from, to string) error {
	q := func(user, set, was string) error {
		return affected(tx.NewUpdate().Model((*memberRow)(nil)).Set("role = ?", set).
			Where("community_id = ? AND user_id = ?", communityID, user).Where(was).Exec(ctx))
	}
	if err := q(from, string(domain.RoleAdmin), "role = 'owner'"); err != nil {
		return err
	}
	if err := q(to, string(domain.RoleOwner), notOwner); err != nil {
		return err
	}
	return affected(tx.NewUpdate().Model((*communityRow)(nil)).Set("owner_id = ?", to).Where("id = ?", communityID).Exec(ctx))
}

// handOnOwned gives each community the user owns to its oldest admin, else its oldest member, and deletes one with
// nobody else in it: in the transaction deleting the user, which communities.owner_id would refuse otherwise.
func handOnOwned(ctx context.Context, tx bun.Tx, userID string) error {
	var owned []string
	if err := tx.NewSelect().Model((*communityRow)(nil)).Column("id").Where("owner_id = ?", userID).Scan(ctx, &owned); err != nil {
		return mapErr(err)
	}
	for _, id := range owned {
		var heirs []string
		if err := tx.NewSelect().Model((*memberRow)(nil)).Column("user_id").Where("community_id = ? AND user_id != ?", id, userID).
			OrderExpr("role = 'admin' DESC, joined_at, user_id").Limit(1).Scan(ctx, &heirs); err != nil {
			return mapErr(err)
		}
		if len(heirs) == 0 {
			if _, err := tx.NewDelete().Model((*communityRow)(nil)).Where("id = ?", id).Exec(ctx); err != nil {
				return mapErr(err)
			}
		} else if err := handOn(ctx, tx, id, userID, heirs[0]); err != nil {
			return err
		}
	}
	return nil
}

// BanUser takes the user out of the community and bans them, or updates the reason of a ban. ErrConflict for the
// owner, ErrNotFound for no such user.
func (s *Store) BanUser(ctx context.Context, b domain.Ban) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		res, err := tx.NewDelete().Model((*memberRow)(nil)).Where("community_id = ? AND user_id = ?", b.CommunityID, b.UserID).
			Where(notOwner).Exec(ctx)
		if err != nil {
			return mapErr(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if owner, err := tx.NewSelect().Model((*communityRow)(nil)).Where("id = ? AND owner_id = ?", b.CommunityID, b.UserID).
				Exists(ctx); err != nil || owner {
				return cmpErr(err, domain.ErrConflict)
			}
		}
		if _, err = tx.NewInsert().Model(&banRow{CommunityID: b.CommunityID, UserID: b.UserID, BannedBy: b.By, Reason: b.Reason, CreatedAt: now()}).
			On("CONFLICT (community_id, user_id) DO UPDATE").Set("reason = EXCLUDED.reason").Exec(ctx); err != nil {
			return foreignKey(err)
		}
		return revokeInvitesOf(ctx, tx, b.CommunityID, b.UserID)
	})
}

// cmpErr is err, else other.
func cmpErr(err, other error) error {
	if err != nil {
		return mapErr(err)
	}
	return other
}

// foreignKey is mapErr, with a row pointing at none (a user who doesn't exist) as ErrNotFound.
func foreignKey(err error) error {
	var se *sqlite.Error
	if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
		return domain.ErrNotFound
	}
	return mapErr(err)
}

func (s *Store) Unban(ctx context.Context, communityID, userID string) error {
	return affected(s.db.NewDelete().Model((*banRow)(nil)).Where("community_id = ? AND user_id = ?", communityID, userID).Exec(ctx))
}

func (s *Store) Bans(ctx context.Context, communityID string) ([]domain.Ban, error) {
	var rows []banRow
	err := s.db.NewSelect().Model(&rows).ColumnExpr("b.*, u.name").Join("JOIN users AS u ON u.id = b.user_id").
		Where("b.community_id = ?", communityID).OrderExpr("lower(u.name), b.user_id").Scan(ctx)
	out := make([]domain.Ban, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}
