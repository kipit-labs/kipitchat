-- +goose Up
-- Private conversations: a text channel with no community, of two people, one per pair, the lower id first. A person
-- is NULL once their account is deleted: the other one keeps what they wrote. With neither left it goes (eraseUser).
CREATE TABLE directs (
    channel_id TEXT PRIMARY KEY REFERENCES channels (id) ON DELETE CASCADE,
    user_a     TEXT REFERENCES users (id) ON DELETE SET NULL,
    user_b     TEXT REFERENCES users (id) ON DELETE SET NULL,
    UNIQUE (user_a, user_b),
    CHECK (user_a < user_b)
) STRICT;
CREATE INDEX directs_user_b ON directs (user_b);

-- Who is in a channel: its community's members, or the two of a private conversation, which pushes every message to
-- them unless they say otherwise (notify_prefs).
CREATE VIEW channel_members AS
    SELECT ch.id AS channel_id, m.user_id, m.role, m.notify, m.joined_at
    FROM members AS m JOIN channels AS ch ON ch.community_id = m.community_id
    UNION ALL
    SELECT channel_id, user_a, 'member', 'all', '' FROM directs WHERE user_a IS NOT NULL
    UNION ALL
    SELECT channel_id, user_b, 'member', 'all', '' FROM directs WHERE user_b IS NOT NULL;

-- +goose Down
DROP VIEW channel_members;
DELETE FROM channels WHERE id IN (SELECT channel_id FROM directs);
DROP TABLE directs;
