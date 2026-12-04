package sqlite

import (
	"context"
	"encoding/json"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
)

// SetTOTP stores the authenticator app's secret, sealed by the use case, and its recovery codes' hashes; "" turns it
// off.
func (s *Store) SetTOTP(ctx context.Context, userID, secret string, recoveryHashes []string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewUpdate().Model((*userRow)(nil)).Set("totp_secret = ?, totp_step = 0", secret).
			Where("id = ?", userID).Exec(ctx)); err != nil {
			return err
		}
		del := tx.NewDelete().Model((*recoveryRow)(nil)).Where("user_id = ?", userID)
		if secret == "" { // off: the codes stay while a passkey does
			del = del.Where("NOT EXISTS (SELECT 1 FROM passkeys WHERE user_id = ?)", userID)
		}
		if _, err := del.Exec(ctx); err != nil {
			return mapErr(err)
		}
		if len(recoveryHashes) == 0 {
			return nil
		}
		rows := make([]recoveryRow, len(recoveryHashes))
		for i, h := range recoveryHashes {
			rows[i] = recoveryRow{UserID: userID, CodeHash: h}
		}
		_, err := tx.NewInsert().Model(&rows).Exec(ctx)
		return mapErr(err)
	})
}

// UseTOTPStep moves the user's last step forward only: two requests with one code can't both pass.
func (s *Store) UseTOTPStep(ctx context.Context, userID string, step int64) error {
	err := affected(s.db.NewUpdate().Model((*userRow)(nil)).Set("totp_step = ?", step).
		Where("id = ? AND totp_step < ?", userID, step).Exec(ctx))
	if domain.IsKind(err, domain.ErrNotFound) {
		return domain.ErrConflict
	}
	return err
}

func (s *Store) UseRecoveryCode(ctx context.Context, userID, hash string) error {
	return affected(s.db.NewDelete().Model((*recoveryRow)(nil)).Where("user_id = ? AND code_hash = ?", userID, hash).Exec(ctx))
}

func (s *Store) CountRecoveryCodes(ctx context.Context, userID string) (int, error) {
	n, err := s.db.NewSelect().Model((*recoveryRow)(nil)).Where("user_id = ?", userID).Count(ctx)
	return n, mapErr(err)
}

func (s *Store) CreatePasskey(ctx context.Context, p accounts.Passkey) (accounts.Passkey, error) {
	row := passkeyRow{ID: ids.New(), UserID: p.UserID, Name: p.Name, CredentialID: p.CredentialID,
		Credential: string(p.Credential), Synced: p.Synced, CreatedAt: now()}
	if _, err := s.db.NewInsert().Model(&row).Exec(ctx); err != nil {
		return accounts.Passkey{}, mapErr(err)
	}
	return row.domain(), nil
}

func (s *Store) ListPasskeys(ctx context.Context, userID string) ([]accounts.Passkey, error) {
	var rows []passkeyRow
	err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Order("id").Scan(ctx)
	out := make([]accounts.Passkey, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, mapErr(err)
}

func (s *Store) GetPasskeyByCredentialID(ctx context.Context, credentialID string) (accounts.Passkey, error) {
	var r passkeyRow
	err := s.db.NewSelect().Model(&r).Where("credential_id = ?", credentialID).Scan(ctx)
	return r.domain(), mapErr(err)
}

func (s *Store) RenamePasskey(ctx context.Context, userID, id, name string) error {
	return affected(s.db.NewUpdate().Model((*passkeyRow)(nil)).Set("name = ?", name).
		Where("user_id = ? AND id = ?", userID, id).Exec(ctx))
}

// DeletePasskey also deletes the recovery codes when it leaves the account no second factor.
func (s *Store) DeletePasskey(ctx context.Context, userID, id string) (accounts.Passkey, error) {
	var r passkeyRow
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewDelete().Model(&r).Where("user_id = ? AND id = ?", userID, id).Returning("*").Exec(ctx)); err != nil {
			return err
		}
		_, err := tx.NewDelete().Model((*recoveryRow)(nil)).Where("user_id = ?", userID).
			Where("NOT EXISTS (SELECT 1 FROM passkeys WHERE user_id = ?)", userID).
			Where("(SELECT totp_secret FROM users WHERE id = ?) = ''", userID).Exec(ctx)
		return mapErr(err)
	})
	return r.domain(), err
}

func (s *Store) RemoveSecondFactors(ctx context.Context, userID string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := affected(tx.NewUpdate().Model((*userRow)(nil)).Set("totp_secret = '', totp_step = 0").Where("id = ?", userID).Exec(ctx)); err != nil {
			return err
		}
		if _, err := tx.NewDelete().Model((*passkeyRow)(nil)).Where("user_id = ?", userID).Exec(ctx); err != nil {
			return mapErr(err)
		}
		_, err := tx.NewDelete().Model((*recoveryRow)(nil)).Where("user_id = ?", userID).Exec(ctx)
		return mapErr(err)
	})
}

// AddRecoveryCodes stores hashes as the user's recovery codes when it has none, in one statement: two passkeys
// added at once can't both.
func (s *Store) AddRecoveryCodes(ctx context.Context, userID string, hashes []string) (bool, error) {
	list, err := json.Marshal(hashes)
	if err != nil {
		return false, err
	}
	res, err := s.db.NewRaw(`INSERT INTO recovery_codes (user_id, code_hash) SELECT ?, value FROM json_each(?)
		WHERE NOT EXISTS (SELECT 1 FROM recovery_codes WHERE user_id = ?)`, userID, string(list), userID).Exec(ctx)
	if err != nil {
		return false, mapErr(err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (s *Store) PasskeyUsed(ctx context.Context, id string, credential []byte, at time.Time) error {
	return affected(s.db.NewUpdate().Model((*passkeyRow)(nil)).Set("credential = ?, last_used_at = ?", string(credential), stamp(at)).
		Where("id = ?", id).Exec(ctx))
}
