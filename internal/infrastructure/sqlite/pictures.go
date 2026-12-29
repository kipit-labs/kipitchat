package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

var _ domain.PictureRepository = (*Store)(nil)

func (s *Store) AddLoosePicture(ctx context.Context, id string, due time.Time) error {
	_, err := s.db.NewRaw("INSERT INTO loose_pictures (id, due_at) VALUES (?, ?)", id, stamp(due)).Exec(ctx)
	return mapErr(err)
}

func (s *Store) LoosePictures(ctx context.Context, limit int) ([]string, error) {
	var ids []string
	err := s.db.NewRaw("SELECT id FROM loose_pictures WHERE due_at <= ? ORDER BY due_at LIMIT ?", now(), limit).Scan(ctx, &ids)
	return ids, mapErr(err)
}

func (s *Store) ForgetLoosePictures(ctx context.Context, ids []string) error {
	_, err := s.db.NewRaw("DELETE FROM loose_pictures WHERE id IN (?)", bun.List(ids)).Exec(ctx)
	return mapErr(err)
}
