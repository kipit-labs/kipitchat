-- +goose Up
-- The person's id at kipitid, which their avatar is drawn from; empty for an account that isn't kipitid's. Those synced
-- before get theirs at the next start (People.FillAvatarIDs), where the issuer is known to be kipitid.
ALTER TABLE users ADD COLUMN avatar_id TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN avatar_id;
