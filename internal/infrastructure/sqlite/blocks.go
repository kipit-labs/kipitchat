package sqlite

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"
)

type blockRow struct {
	bun.BaseModel `bun:"table:blocks,alias:b"`

	BlockerID string `bun:"blocker_id,pk"`
	BlockedID string `bun:"blocked_id,pk"`
	CreatedAt time.Time
}

// notBlockedBy is the condition that reader, a column, didn't block author, another: what the server keeps back from
// who blocked (unread marks, mentions, pushes).
func notBlockedBy(reader, author string) string {
	return "NOT EXISTS (SELECT 1 FROM blocks AS bl WHERE bl.blocker_id = " + reader + " AND bl.blocked_id = " + author + ")"
}

func (s *Store) CreateBlock(ctx context.Context, b social.Block) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error { return createBlock(ctx, tx, b) })
}

// createBlock ends the pair's friendship or request with the block. One there already changes nothing: the request
// that the blocked person sent since stays theirs to see.
func createBlock(ctx context.Context, tx bun.Tx, b social.Block) error {
	res, err := tx.NewInsert().Model(&blockRow{BlockerID: b.BlockerID, BlockedID: b.BlockedID, CreatedAt: stamp(b.CreatedAt)}).
		On("CONFLICT DO NOTHING").Exec(ctx)
	if err != nil {
		return mapErr(err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	ua, ub := pair(b.BlockerID, b.BlockedID)
	_, err = tx.NewDelete().Model((*friendshipRow)(nil)).Where("user_a = ? AND user_b = ?", ua, ub).Exec(ctx)
	return mapErr(err)
}

func (s *Store) DeleteBlock(ctx context.Context, blockerID, blockedID string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error { return deleteBlock(ctx, tx, blockerID, blockedID) })
}

func deleteBlock(ctx context.Context, tx bun.Tx, blockerID, blockedID string) error {
	if err := affected(tx.NewDelete().Model((*blockRow)(nil)).Where("blocker_id = ? AND blocked_id = ?", blockerID, blockedID).Exec(ctx)); err != nil {
		return err
	}
	ua, ub := pair(blockerID, blockedID)
	_, err := tx.NewDelete().Model((*friendshipRow)(nil)).
		Where("user_a = ? AND user_b = ? AND requested_by = ? AND accepted_at IS NULL", ua, ub, blockedID).Exec(ctx)
	return mapErr(err)
}

func (s *Store) BlocksBetween(ctx context.Context, a, b string) (ab, ba bool, err error) {
	var ids []string
	err = s.db.NewSelect().Model((*blockRow)(nil)).Column("blocker_id").
		Where("(blocker_id = ? AND blocked_id = ?) OR (blocker_id = ? AND blocked_id = ?)", a, b, b, a).Scan(ctx, &ids)
	for _, id := range ids {
		ab, ba = ab || id == a, ba || id == b
	}
	return ab, ba, mapErr(err)
}

func (s *Store) ListBlocks(ctx context.Context, blockerID string) ([]social.Person, error) {
	out := []social.Person{}
	err := s.db.NewRaw(`SELECT u.id, u.name, u.picture, u.avatar_id FROM blocks AS b JOIN users AS u ON u.id = b.blocked_id
		WHERE b.blocker_id = ? ORDER BY b.created_at DESC, u.id`, blockerID).Scan(ctx, &out)
	return out, mapErr(err)
}

// moveBlocks gives account to the blocks person from made and those made of them, in the transaction deleting them, once
// their friendships moved (moveFriendships): a block ends the friendship it now meets, and only a request from the
// person blocked stays.
func moveBlocks(ctx context.Context, tx bun.Tx, from, to string) error {
	for _, q := range []*bun.RawQuery{
		tx.NewRaw(`INSERT OR IGNORE INTO blocks (blocker_id, blocked_id, created_at)
			SELECT ?, blocked_id, created_at FROM blocks WHERE blocker_id = ? AND blocked_id != ?`, to, from, to),
		tx.NewRaw(`INSERT OR IGNORE INTO blocks (blocker_id, blocked_id, created_at)
			SELECT blocker_id, ?, created_at FROM blocks WHERE blocked_id = ? AND blocker_id != ?`, to, from, to),
		tx.NewRaw(`DELETE FROM friendships AS f WHERE ? IN (f.user_a, f.user_b) AND EXISTS (SELECT 1 FROM blocks AS b
			WHERE ? IN (b.blocker_id, b.blocked_id) AND min(b.blocker_id, b.blocked_id) = f.user_a AND max(b.blocker_id, b.blocked_id) = f.user_b
			AND (f.accepted_at IS NOT NULL OR f.requested_by = b.blocker_id))`, to, to),
	} {
		if _, err := q.Exec(ctx); err != nil {
			return mapErr(err)
		}
	}
	return nil
}
