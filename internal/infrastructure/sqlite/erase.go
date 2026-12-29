package sqlite

import (
	"context"

	"github.com/uptrace/bun"
)

// ownRows deletes what is a person's alone: their mentions, read states, notify levels, push subscriptions and
// reactions. Their user columns have no cascade, so a deletion of the user that forgets this fails.
var ownRows = []string{
	"DELETE FROM mentions WHERE user_id = ?",
	"DELETE FROM read_states WHERE user_id = ?",
	"DELETE FROM notify_prefs WHERE user_id = ?",
	"DELETE FROM push_subscriptions WHERE user_id = ?",
	"DELETE FROM reactions WHERE user_id = ?",
}

func dropOwnRows(ctx context.Context, tx bun.Tx, userID string) error {
	for _, q := range ownRows {
		if _, err := tx.ExecContext(ctx, q, userID); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// eraseUser takes everything of the user's out of kipitchat but their communities (handOnOwned): their own rows
// (dropOwnRows), the mentions their messages made, their messages' bodies (eraseMessagesOf) and the conversations no one
// is left in (dropDirects). Every way an account goes calls it in its transaction: deleting it, an instance admin
// deleting it, leaving kipitchat, a deletion at kipitid.
func eraseUser(ctx context.Context, tx bun.Tx, userID string) error {
	if err := dropOwnRows(ctx, tx, userID); err != nil {
		return err
	}
	if err := dropDirects(ctx, tx, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM mentions WHERE message_id IN (SELECT id FROM messages WHERE author_id = ?)",
		userID); err != nil {
		return mapErr(err)
	}
	return eraseMessagesOf(ctx, tx, userID)
}

// inCommunity is the condition that a row's channel_id is a channel of community ?.
const inCommunity = "channel_id IN (SELECT id FROM channels WHERE community_id = ?)"

// forgetIn forgets the user's mentions, read states and notify levels in the community, in the transaction taking them
// out of it (leaving, a kick, a ban): joining again starts afresh. Their messages stay.
func forgetIn(ctx context.Context, tx bun.Tx, communityID, userID string) error {
	for _, table := range []string{"mentions", "read_states", "notify_prefs"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE user_id = ? AND "+inCommunity, userID, communityID); err != nil {
			return mapErr(err)
		}
	}
	return nil
}
