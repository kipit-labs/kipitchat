package sqlite

import (
	"context"
	"encoding/json"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

func (s *Store) SavePreview(ctx context.Context, m domain.Message, p domain.Preview, due time.Time) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewRaw(`INSERT INTO previews (message_id, preview, picture_id, due_at)
			SELECT id, ?, nullif(?, ''), ? FROM messages WHERE id = ? AND channel_id = ? AND deleted_at IS NULL AND body = ?
			ON CONFLICT DO NOTHING`, string(b), p.PictureID, stamp(due), m.ID, m.ChannelID, m.Body).Exec(ctx)); err != nil {
			return err
		}
		if p.PictureID == "" {
			return nil
		}
		return affected(tx.ExecContext(ctx, "DELETE FROM loose_pictures WHERE id = ?", p.PictureID))
	})
}

func (s *Store) RemovePreview(ctx context.Context, channelID, id, by string) error {
	return affected(s.db.NewRaw(`DELETE FROM previews WHERE message_id = (SELECT id FROM messages WHERE id = ? AND channel_id = ? AND author_id = ?)
		AND `+memberOf(""), id, channelID, by, by, channelID).Exec(ctx))
}

func (s *Store) DropPreviews(ctx context.Context) error {
	_, err := s.db.NewRaw("DELETE FROM previews WHERE due_at <= ?", now()).Exec(ctx)
	return mapErr(err)
}
