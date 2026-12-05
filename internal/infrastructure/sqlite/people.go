package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// People is the store as kipitid's client.People: the people of its world, by their subject at issuer. Those who
// haven't signed in here are users with no email.
type People struct {
	s      *Store
	issuer string
}

var _ client.People = People{}

// People keeps kipitid's people, issuer's subjects.
func (s *Store) People(issuer string) People { return People{s: s, issuer: issuer} }

// cursorSetting holds the sync's client.Cursor, as JSON.
const cursorSetting = "kipitid_cursor"

// UpsertUser keeps kipitid's profile and ban, not u.SessionsRevokedAt: that is any sign-out, of one kipitid session too,
// and the sign-ins from the user's other ones must still start sessions. RevokeSessions keeps the sign-outs everywhere.
func (p People) UpsertUser(ctx context.Context, u client.User) error {
	row := userRow{ID: ids.New(), Name: u.Name, Language: u.Language, CreatedAt: now(), KipitidBanned: u.Banned}
	// A language kipitchat doesn't know (kipitid's newer ones) follows the browser rather than stall the sync.
	if row.Language != "en" && row.Language != "fr" {
		row.Language = ""
	}
	return p.s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var id string
		err := tx.NewSelect().Model((*userRow)(nil)).Column("id").Where(of("u.id"), p.issuer, u.Subject).Scan(ctx, &id)
		if errors.Is(err, sql.ErrNoRows) {
			if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
				return mapErr(err)
			}
			_, err = insertIdentity(ctx, tx, accounts.ExternalIdentity{UserID: row.ID, Issuer: p.issuer, Subject: u.Subject})
			return err
		} else if err != nil {
			return mapErr(err)
		}
		_, err = tx.NewUpdate().Model(&row).Column("name", "language", "kipitid_banned").Where("id = ?", id).Exec(ctx)
		return mapErr(err)
	})
}

// of is the condition that column holds the user id of an issuer's subject: the issuer and subject are its arguments.
func of(column string) string {
	return column + " IN (SELECT user_id FROM identities WHERE issuer = ? AND subject = ?)"
}

// DeleteUser deletes the user as their own account deletion does: every table with a user column cascades, the
// communities they own pass on (handOnOwned), their messages are emptied and their unreads and push go (eraseUser).
func (p People) DeleteUser(ctx context.Context, subject string) error {
	return p.s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var ids []string
		if err := tx.NewSelect().Model((*userRow)(nil)).Column("id").Where(of("u.id"), p.issuer, subject).Scan(ctx, &ids); err != nil {
			return mapErr(err)
		}
		for _, id := range ids {
			if err := handOnOwned(ctx, tx, id); err != nil {
				return err
			}
			if err := eraseUser(ctx, tx, id); err != nil {
				return err
			}
		}
		_, err := tx.NewDelete().Model((*userRow)(nil)).Where(of("u.id"), p.issuer, subject).Exec(ctx)
		return mapErr(err)
	})
}

// RevokeSessions ends the user's sessions from before: with a sid, those signed in from that kipitid session and those
// that recorded none. A session from a kipitid sign-in is dated when kipitid signed in (kipitid's clock, like before):
// a sign-in held past the sign-out starts a session dated after it. A sign-out everywhere (no sid) also keeps before
// for the sign-ins kipitid made earlier, still to start one.
func (p People) RevokeSessions(ctx context.Context, subject, sid string, before time.Time) error {
	return p.s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if sid == "" {
			if _, err := tx.NewUpdate().Model((*userRow)(nil)).Set("sessions_revoked_at = ?", stamp(before)).
				Where(of("u.id"), p.issuer, subject).
				Where("sessions_revoked_at IS NULL OR sessions_revoked_at < ?", stamp(before)).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		q := tx.NewDelete().Model((*sessionRow)(nil)).Where(of("user_id"), p.issuer, subject).Where("created_at < ?", stamp(before))
		if sid != "" {
			q = q.Where("sid = ? OR sid = ''", sid)
		}
		_, err := q.Exec(ctx)
		return mapErr(err)
	})
}

func (p People) UserID(ctx context.Context, subject string) (string, error) {
	var id string
	err := p.s.db.NewSelect().Model((*identityRow)(nil)).Column("user_id").Where("issuer = ? AND subject = ?", p.issuer, subject).
		Scan(ctx, &id)
	return id, notFound(err)
}

func (p People) Subject(ctx context.Context, userID string) (string, error) {
	var subject string
	err := p.s.db.NewSelect().Model((*identityRow)(nil)).Column("subject").Where("user_id = ? AND issuer = ?", userID, p.issuer).
		Scan(ctx, &subject)
	return subject, notFound(err)
}

// notFound is mapErr with the client's not found: social.ErrNotFound, which kipitchat's domain doesn't know.
func notFound(err error) error {
	if err = mapErr(err); domain.IsKind(err, domain.ErrNotFound) {
		return social.ErrNotFound
	}
	return err
}

func (p People) Subjects(ctx context.Context) ([]string, error) {
	var subjects []string
	err := p.s.db.NewSelect().Model((*identityRow)(nil)).Column("subject").Where("issuer = ?", p.issuer).Order("subject").
		Scan(ctx, &subjects)
	return subjects, mapErr(err)
}

func (p People) Cursor(ctx context.Context) (client.Cursor, error) {
	var c client.Cursor
	raw, err := p.s.Setting(ctx, cursorSetting)
	if err != nil || raw == "" {
		return c, err
	}
	return c, json.Unmarshal([]byte(raw), &c)
}

func (p People) SetCursor(ctx context.Context, c client.Cursor) error {
	b, _ := json.Marshal(c)
	return p.s.SetSetting(ctx, cursorSetting, string(b))
}
