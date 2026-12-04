package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// liveCommunityInvite holds for a community_invites row (alias ci) that still lets people in: not revoked, expired
// nor used up. Its maker losing their admin role revoked it (revokeInvitesOf).
const liveCommunityInvite = `ci.revoked_at IS NULL AND (ci.expires_at IS NULL OR ci.expires_at > ?) AND (ci.max_uses = 0 OR ci.uses < ci.max_uses)`

// deadInvitesKept is how long an invite that no longer lets anyone in stays in the table.
const deadInvitesKept = 30 * 24 * time.Hour

// purgeInvites deletes the invites revoked, expired or used up over deadInvitesKept ago (used up: made then). Open runs
// it. shortcut: only at startup; run it on a ticker if a server runs for months.
func (s *Store) purgeInvites(ctx context.Context) error {
	before := now().Add(-deadInvitesKept)
	_, err := s.db.NewDelete().Model((*communityInviteRow)(nil)).Where("ci.revoked_at < ?", before).
		WhereOr("ci.expires_at < ?", before).WhereOr("ci.max_uses > 0 AND ci.uses >= ci.max_uses AND ci.created_at < ?", before).Exec(ctx)
	return mapErr(err)
}

func (s *Store) CreateCommunityInvite(ctx context.Context, i domain.CommunityInvite) error {
	row := communityInviteRow{Code: i.Code, CommunityID: i.CommunityID, CreatedBy: i.CreatedBy, MaxUses: i.MaxUses,
		ExpiresAt: tsp(i.ExpiresAt), CreatedAt: now()}
	_, err := s.db.NewInsert().Model(&row).Exec(ctx)
	return mapErr(err)
}

func (s *Store) CommunityInvite(ctx context.Context, code string) (domain.CommunityInvite, error) {
	var r communityInviteRow
	err := s.db.NewSelect().Model(&r).Where("ci.code = ?", code).Where(liveCommunityInvite, now()).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) CommunityInvites(ctx context.Context, communityID string) ([]domain.CommunityInvite, error) {
	var rows []communityInviteRow
	err := s.db.NewSelect().Model(&rows).Where("ci.community_id = ?", communityID).Where(liveCommunityInvite, now()).
		Order("ci.created_at DESC", "ci.code").Scan(ctx)
	out := make([]domain.CommunityInvite, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) RevokeCommunityInvite(ctx context.Context, communityID, code string) error {
	return affected(s.db.NewUpdate().Model((*communityInviteRow)(nil)).Set("revoked_at = ?", now()).
		Where("community_id = ? AND code = ? AND revoked_at IS NULL", communityID, code).Exec(ctx))
}

// JoinCommunity checks the invite, the ban and the membership, adds the member and counts the use in one
// transaction: two people can't take an invite's last use.
func (s *Store) JoinCommunity(ctx context.Context, code, userID string) (domain.Community, error) {
	var c communityRow
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var i communityInviteRow
		res, err := tx.NewUpdate().Model(&i).Set("uses = uses + 1").Where("ci.code = ?", code).Where(liveCommunityInvite, now()).
			Returning("*").Exec(ctx)
		if err := affected(res, err); err != nil {
			return err
		}
		if banned, err := tx.NewSelect().Model((*banRow)(nil)).Where("community_id = ? AND user_id = ?", i.CommunityID, userID).
			Exists(ctx); err != nil || banned {
			return cmpErr(err, domain.ErrForbidden)
		}
		m := memberRow{CommunityID: i.CommunityID, UserID: userID, Role: string(domain.RoleMember), JoinedAt: now()}
		if _, err := tx.NewInsert().Model(&m).Exec(ctx); err != nil {
			return mapErr(err)
		}
		return mapErr(tx.NewSelect().Model(&c).Where("c.id = ?", i.CommunityID).Scan(ctx))
	})
	return c.domain(), err
}
