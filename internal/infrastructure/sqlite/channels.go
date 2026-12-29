package sqlite

import (
	"context"
	"slices"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

func (s *Store) Channels(ctx context.Context, me, communityID string) ([]domain.Channel, error) {
	var rows []channelRow
	err := s.db.NewSelect().Model(&rows).Where("ch.community_id = ?", communityID).Where(channelsOf, me).Order("ch.position", "ch.id").Scan(ctx)
	out := make([]domain.Channel, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
		out[i].Position = i
	}
	return out, mapErr(err)
}

// channelsOf is the condition that channel ch is one user ? is in.
const channelsOf = "ch.id IN (SELECT channel_id FROM channel_members WHERE user_id = ?)"

func (s *Store) Channel(ctx context.Context, me, id string) (domain.Channel, error) {
	var r channelRow
	err := s.db.NewSelect().Model(&r).Where("ch.id = ?", id).Where(memberOf(""), me, id).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) CreateChannel(ctx context.Context, c domain.Channel) (domain.Channel, error) {
	row := channelRow{ID: c.ID, CommunityID: c.CommunityID, Kind: string(c.Kind), Name: c.Name, Private: c.Private, CreatedAt: now()}
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := tx.NewSelect().Model((*channelRow)(nil)).ColumnExpr("coalesce(max(position) + 1, 0)").
			Where("community_id = ?", c.CommunityID).Scan(ctx, &row.Position); err != nil {
			return mapErr(err)
		}
		_, err := tx.NewInsert().Model(&row).Exec(ctx)
		return foreignKey(err)
	})
	return row.domain(), err
}

func (s *Store) RenameChannel(ctx context.Context, id, name string) error {
	return affected(s.db.NewUpdate().Model((*channelRow)(nil)).Set("name = ?", name).Where("id = ?", id).Exec(ctx))
}

func (s *Store) DeleteChannel(ctx context.Context, id string) error {
	return affected(s.db.NewDelete().Model((*channelRow)(nil)).Where("id = ?", id).Exec(ctx))
}

// OrderChannels numbers the community's channels in the order of ids, read and written in one transaction.
func (s *Store) OrderChannels(ctx context.Context, communityID string, ids []string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var have []string
		if err := tx.NewSelect().Model((*channelRow)(nil)).Column("id").Where("community_id = ?", communityID).Scan(ctx, &have); err != nil {
			return mapErr(err)
		}
		for _, id := range ids {
			if !slices.Contains(have, id) {
				return domain.ErrNotFound // another community's, or none
			}
		}
		want := slices.Clone(ids)
		slices.Sort(have)
		slices.Sort(want)
		if !slices.Equal(have, want) {
			return domain.ErrInvalid
		}
		for pos, id := range ids {
			if _, err := tx.NewUpdate().Model((*channelRow)(nil)).Set("position = ?", pos).Where("id = ?", id).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		return nil
	})
}

func (s *Store) ChannelMembers(ctx context.Context, id string) ([]domain.Member, error) {
	var rows []memberRow
	err := s.members(&rows).Where("m.community_id = (SELECT community_id FROM channels WHERE id = ?)", id).
		Where("m.user_id IN (SELECT user_id FROM channel_members WHERE channel_id = ?)", id).Scan(ctx)
	out := make([]domain.Member, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) AddToChannel(ctx context.Context, id, userID string) error {
	// Added already, the row is written over: it counts as added.
	return affected(s.db.ExecContext(ctx, `INSERT OR REPLACE INTO channel_people (channel_id, community_id, user_id)
		SELECT ch.id, m.community_id, m.user_id FROM channels AS ch JOIN members AS m ON m.community_id = ch.community_id
		WHERE ch.id = ? AND ch.private = 1 AND m.user_id = ?`, id, userID))
}

func (s *Store) RemoveFromChannel(ctx context.Context, id, userID string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.ExecContext(ctx, "DELETE FROM channel_people WHERE channel_id = ? AND user_id = ?", id, userID)); err != nil {
			return err
		}
		return forgetBarred(ctx, tx, userID)
	})
}
