package sqlite

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"
)

// The store as social.Repo: kipitid's friendships, which its sync alone writes (SyncedFriendships), or kipitchat's own
// once it left kipitid.
var _ social.Repo = (*Store)(nil)

// friendshipRow is one per pair, the lower id first.
type friendshipRow struct {
	bun.BaseModel `bun:"table:friendships,alias:f"`

	UserA       string `bun:"user_a,pk"`
	UserB       string `bun:"user_b,pk"`
	RequestedBy string
	CreatedAt   time.Time
	AcceptedAt  *time.Time
}

func pair(a, b string) (string, string) { return min(a, b), max(a, b) }

func (r friendshipRow) social() social.Friendship {
	addressee := r.UserA
	if r.RequestedBy == r.UserA {
		addressee = r.UserB
	}
	return social.Friendship{RequesterID: r.RequestedBy, AddresseeID: addressee, Accepted: r.AcceptedAt != nil, CreatedAt: r.CreatedAt}
}

// GetPerson is public for everyone: visibility is about a person's posts, and kipitchat's people have none.
func (s *Store) GetPerson(ctx context.Context, id string) (social.Person, social.Visibility, error) {
	u, err := s.GetUser(ctx, id)
	return social.Person{ID: u.ID, Name: u.Name, Picture: u.Picture, AvatarID: u.AvatarID}, social.VisibilityPublic, err
}

func (s *Store) GetFriendship(ctx context.Context, a, b string) (social.Friendship, error) {
	var r friendshipRow
	ua, ub := pair(a, b)
	if err := s.db.NewSelect().Model(&r).Where("user_a = ? AND user_b = ?", ua, ub).Scan(ctx); err != nil {
		return social.Friendship{}, mapErr(err)
	}
	return r.social(), nil
}

func (s *Store) CreateFriendship(ctx context.Context, f social.Friendship) error {
	return createFriendship(ctx, s.db, f)
}

func createFriendship(ctx context.Context, db bun.IDB, f social.Friendship) error {
	ua, ub := pair(f.RequesterID, f.AddresseeID)
	_, err := db.NewInsert().Model(&friendshipRow{UserA: ua, UserB: ub, RequestedBy: f.RequesterID, CreatedAt: stamp(f.CreatedAt)}).Exec(ctx)
	return mapErr(err)
}

func (s *Store) AcceptFriendship(ctx context.Context, requesterID, addresseeID string, at time.Time) error {
	return acceptFriendship(ctx, s.db, requesterID, addresseeID, at)
}

func acceptFriendship(ctx context.Context, db bun.IDB, requesterID, addresseeID string, at time.Time) error {
	ua, ub := pair(requesterID, addresseeID)
	return affected(db.NewUpdate().Model((*friendshipRow)(nil)).Set("accepted_at = ?", stamp(at)).
		Where("user_a = ? AND user_b = ? AND requested_by = ? AND accepted_at IS NULL", ua, ub, requesterID).Exec(ctx))
}

func (s *Store) DeleteFriendship(ctx context.Context, a, b string) error {
	return deleteFriendship(ctx, s.db, a, b)
}

func deleteFriendship(ctx context.Context, db bun.IDB, a, b string) error {
	ua, ub := pair(a, b)
	return affected(db.NewDelete().Model((*friendshipRow)(nil)).Where("user_a = ? AND user_b = ?", ua, ub).Exec(ctx))
}

func (s *Store) ListConnections(ctx context.Context, userID string) ([]social.Connection, error) {
	var rows []struct {
		friendshipRow
		ID       string `bun:"id"`
		Name     string `bun:"name"`
		Picture  string `bun:"picture"`
		AvatarID string `bun:"avatar_id"`
	}
	err := s.db.NewSelect().TableExpr("friendships AS f").
		Join("JOIN users AS u ON u.id = CASE WHEN f.user_a = ? THEN f.user_b ELSE f.user_a END", userID).
		ColumnExpr("f.*, u.id, u.name, u.picture, u.avatar_id").
		Where("? IN (f.user_a, f.user_b)", userID).
		Where("(f.accepted_at IS NOT NULL OR f.requested_by = ? OR "+notBlockedBy("?", "f.requested_by")+")", userID, userID).
		OrderExpr("COALESCE(f.accepted_at, f.created_at) DESC, u.id").Scan(ctx, &rows)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]social.Connection, len(rows))
	for i, r := range rows {
		c := social.Connection{Person: social.Person{ID: r.ID, Name: r.Name, Picture: r.Picture, AvatarID: r.AvatarID}, Relation: r.social().RelationFor(userID), Since: r.CreatedAt}
		if r.AcceptedAt != nil {
			c.Since = *r.AcceptedAt
		}
		out[i] = c
	}
	return out, nil
}

// moveFriendships gives account to the friendships of person from, in the transaction deleting them: kipitid's, so
// they win over any the account has, but for one accepted here, which linking sends kipitid.
func moveFriendships(ctx context.Context, tx bun.Tx, from, to string) error {
	var fs []friendshipRow
	if err := tx.NewSelect().Model(&fs).Where("? IN (user_a, user_b)", from).Scan(ctx); err != nil {
		return mapErr(err)
	}
	for _, f := range fs {
		other := f.UserA
		if other == from {
			other = f.UserB
		}
		if other == to {
			continue
		}
		f.UserA, f.UserB = pair(to, other)
		if f.RequestedBy == from {
			f.RequestedBy = to
		}
		if _, err := tx.NewInsert().Model(&f).On("CONFLICT (user_a, user_b) DO UPDATE").Set("requested_by = excluded.requested_by").
			Set("created_at = excluded.created_at").Set("accepted_at = coalesce(f.accepted_at, excluded.accepted_at)").Exec(ctx); err != nil {
			return mapErr(err)
		}
	}
	return nil
}
