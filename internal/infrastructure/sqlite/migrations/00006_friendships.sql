-- +goose Up
-- kipitid's friendships, as its sync brings them: one row per pair, the lower id first. Pending until accepted_at.
CREATE TABLE friendships (
    user_a       TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    user_b       TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    requested_by TEXT NOT NULL CHECK (requested_by IN (user_a, user_b)),
    created_at   TEXT NOT NULL,
    accepted_at  TEXT,
    PRIMARY KEY (user_a, user_b),
    CHECK (user_a < user_b)
) STRICT;
CREATE INDEX friendships_user_b ON friendships (user_b);

-- The friendships synced so far were dropped: no epoch makes the next sync take a snapshot, which has them all. The
-- cursor stays, it says the database holds kipitid's people.
UPDATE settings SET value = '{"Epoch":"","Seq":1}' WHERE key = 'kipitid_cursor';

-- +goose Down
DROP TABLE friendships;
