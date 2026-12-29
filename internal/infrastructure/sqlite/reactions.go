package sqlite

import (
	"context"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// reactionsOf is the column of a message's reactions, oldest first, as JSON.
const reactionsOf = `(SELECT json_group_array(json_object('emoji', re.emoji, 'user_id', re.user_id, 'name', ru.name) ORDER BY re.created_at, re.user_id)
	FROM reactions AS re JOIN users AS ru ON ru.id = re.user_id WHERE re.message_id = msg.id) AS reactions`

// AddReaction checks who reacts inside the write: by must be in the channel still, and the message not deleted.
func (s *Store) AddReaction(ctx context.Context, channelID, id, by, emoji string, limit int) (added bool, err error) {
	err = s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var has, total int
		if err := tx.NewRaw("SELECT coalesce(sum(user_id = ? AND emoji = ?), 0), count(*) FROM reactions WHERE message_id = ?", by, emoji, id).
			Scan(ctx, &has, &total); err != nil {
			return mapErr(err)
		}
		if has > 0 {
			return nil
		}
		if total >= limit {
			return domain.ErrConflict
		}
		added = true
		return affected(tx.NewRaw(`INSERT INTO reactions (message_id, user_id, emoji, created_at) SELECT msg.id, ?, ?, ? FROM messages AS msg
			WHERE msg.id = ? AND msg.channel_id = ? AND msg.deleted_at IS NULL AND `+memberOf(""), by, emoji, now(), id, channelID, by, channelID).Exec(ctx))
	})
	return added && err == nil, err
}

// RemoveReaction checks inside the write too that by is in the channel still.
func (s *Store) RemoveReaction(ctx context.Context, channelID, id, by, emoji string) (removed bool, err error) {
	err = affected(s.db.NewRaw(`DELETE FROM reactions WHERE message_id = ? AND user_id = ? AND emoji = ?
		AND EXISTS (SELECT 1 FROM messages AS msg WHERE msg.id = message_id AND msg.channel_id = ?) AND `+memberOf(""), id, by, emoji, channelID, by, channelID).Exec(ctx))
	if domain.IsKind(err, domain.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// moveReactions gives account to the reactions of person from, in the transaction deleting them: those both made count once.
func moveReactions(ctx context.Context, tx bun.Tx, from, to string) error {
	_, err := tx.ExecContext(ctx, "UPDATE OR IGNORE reactions SET user_id = ? WHERE user_id = ?", to, from)
	return mapErr(err)
}
