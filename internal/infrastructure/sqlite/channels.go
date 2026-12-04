package sqlite

import (
	"context"
	"slices"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

func (s *Store) Channels(ctx context.Context, communityID string) ([]domain.Channel, error) {
	var rows []channelRow
	err := s.db.NewSelect().Model(&rows).Where("ch.community_id = ?", communityID).Order("ch.position", "ch.id").Scan(ctx)
	out := make([]domain.Channel, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) Channel(ctx context.Context, id string) (domain.Channel, error) {
	var r channelRow
	err := s.db.NewSelect().Model(&r).Where("ch.id = ?", id).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) CreateChannel(ctx context.Context, c domain.Channel) (domain.Channel, error) {
	row := channelRow{ID: c.ID, CommunityID: c.CommunityID, Kind: string(c.Kind), Name: c.Name, CreatedAt: now()}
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
