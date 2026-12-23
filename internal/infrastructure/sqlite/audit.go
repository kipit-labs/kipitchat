package sqlite

import (
	"context"
	"strings"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/ids"
)

func (s *Store) Record(ctx context.Context, e accounts.AuditEvent) error {
	row := auditRow{ID: ids.New(), At: stamp(e.At), Kind: e.Kind, Email: e.Email, Actor: e.Actor, IP: e.IP, Net: e.Net,
		UserAgent: e.UserAgent, Detail: e.Detail}
	_, err := s.db.NewInsert().Model(&row).Exec(ctx)
	return mapErr(err)
}

// likeEscape makes text match itself in a LIKE pattern with ESCAPE '\'.
var likeEscape = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)

func (s *Store) ListAudit(ctx context.Context, f accounts.AuditFilter, before string, limit int) ([]accounts.AuditEvent, error) {
	var rows []auditRow
	q := s.db.NewSelect().Model(&rows).Order("id DESC").Limit(limit)
	if before != "" {
		q = q.Where("id < ?", before)
	}
	if len(f.Kinds) > 0 {
		q = q.Where("kind IN (?)", bun.List(f.Kinds))
	}
	if f.Email != "" {
		q = q.Where("email = ? COLLATE NOCASE", f.Email)
	}
	if f.Actor != "" {
		q = q.Where("actor = ? COLLATE NOCASE", f.Actor)
	}
	if f.Net != "" {
		q = q.Where("net = ?", f.Net)
	}
	if !f.From.IsZero() {
		q = q.Where("at >= ?", stamp(f.From))
	}
	if !f.To.IsZero() {
		q = q.Where("at <= ?", stamp(f.To))
	}
	if f.Q != "" {
		// shortcut: LIKE '%…%' reads every row the other filters leave, a full scan that grows with the log; move to
		// FTS5 when a year of it gets big.
		like := "%" + likeEscape.Replace(f.Q) + "%"
		q = q.Where(`(email LIKE ?0 ESCAPE '\' OR actor LIKE ?0 ESCAPE '\' OR detail LIKE ?0 ESCAPE '\' OR ip LIKE ?0 ESCAPE '\'
			OR user_agent LIKE ?0 ESCAPE '\')`, like)
	}
	err := q.Scan(ctx)
	out := make([]accounts.AuditEvent, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

// PruneAudit reads the whole log: once a day, it needs no index on at.
func (s *Store) PruneAudit(ctx context.Context, before time.Time) error {
	_, err := s.db.NewDelete().Model((*auditRow)(nil)).Where("at < ?", stamp(before)).
		Where(`NOT (kind IN (?0) AND email IN (SELECT email FROM users)
			AND at = (SELECT max(at) FROM audit_events AS last WHERE last.email = audit.email AND last.kind IN (?0)))`,
			bun.List(accounts.SignInKinds)).Exec(ctx)
	return mapErr(err)
}

func (s *Store) Failures(ctx context.Context, kind accounts.AuditKind, email, net string, since time.Time) (int, error) {
	resets := []accounts.AuditKind{accounts.AuditSignIn, accounts.AuditPasswordReset, accounts.AuditPasswordChanged}
	if kind == accounts.AuditMFAFailed {
		resets = resets[:1]
	}
	q := s.db.NewSelect().Model((*auditRow)(nil)).
		Where("email = ? AND kind = ? AND at > ?", email, kind, stamp(since)).
		Where("at > COALESCE((SELECT max(at) FROM audit_events WHERE email = ? AND kind IN (?)), '')", email, bun.List(resets))
	if net != "" {
		q = q.Where("net = ?", net)
	}
	n, err := q.Count(ctx)
	return n, mapErr(err)
}
