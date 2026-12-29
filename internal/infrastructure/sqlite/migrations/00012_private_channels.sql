-- +goose Up
-- A private channel is seen by its community's owner and admins, and by the members added to it (channel_people).
ALTER TABLE channels ADD COLUMN private INTEGER NOT NULL DEFAULT 0 CHECK (private IN (0, 1));

-- Who was added to a private channel. They go with their membership, so no way out of a community can forget it.
CREATE TABLE channel_people (
    channel_id   TEXT NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    community_id TEXT NOT NULL,
    user_id      TEXT NOT NULL,
    PRIMARY KEY (channel_id, user_id),
    FOREIGN KEY (community_id, user_id) REFERENCES members (community_id, user_id) ON DELETE CASCADE
) STRICT;
CREATE INDEX channel_people_member ON channel_people (community_id, user_id);

-- Who is in a channel: its community's members, only those above for a private one, or the two of a private
-- conversation. The one place that says so: whatever reads a channel goes through it.
DROP VIEW channel_members;
CREATE VIEW channel_members AS
    SELECT ch.id AS channel_id, m.user_id, m.role, m.notify, m.joined_at
    FROM members AS m JOIN channels AS ch ON ch.community_id = m.community_id
    WHERE ch.private = 0 OR m.role IN ('owner', 'admin')
        OR EXISTS (SELECT 1 FROM channel_people AS p WHERE p.channel_id = ch.id AND p.user_id = m.user_id)
    UNION ALL
    SELECT channel_id, user_a, 'member', 'all', '' FROM directs WHERE user_a IS NOT NULL
    UNION ALL
    SELECT channel_id, user_b, 'member', 'all', '' FROM directs WHERE user_b IS NOT NULL;

-- +goose Down
-- Without the column a private channel would show to everyone: it goes, with what was said in it.
DELETE FROM channels WHERE private = 1;
DROP VIEW channel_members;
CREATE VIEW channel_members AS
    SELECT ch.id AS channel_id, m.user_id, m.role, m.notify, m.joined_at
    FROM members AS m JOIN channels AS ch ON ch.community_id = m.community_id
    UNION ALL
    SELECT channel_id, user_a, 'member', 'all', '' FROM directs WHERE user_a IS NOT NULL
    UNION ALL
    SELECT channel_id, user_b, 'member', 'all', '' FROM directs WHERE user_b IS NOT NULL;
DROP TABLE channel_people;
ALTER TABLE channels DROP COLUMN private;
