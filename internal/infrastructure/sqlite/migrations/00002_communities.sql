-- +goose Up
-- Communities and their channels (phase 2).
CREATE TABLE communities (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    -- A community has an owner: deleting their account first passes it on (handOnOwned), so a deletion that forgets fails.
    owner_id   TEXT NOT NULL REFERENCES users (id),
    created_at TEXT NOT NULL
) STRICT;

CREATE INDEX communities_owner ON communities (owner_id);

CREATE TABLE members (
    community_id TEXT NOT NULL REFERENCES communities (id) ON DELETE CASCADE,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role         TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'member')),
    joined_at    TEXT NOT NULL,
    PRIMARY KEY (community_id, user_id)
) STRICT;

CREATE INDEX members_user ON members (user_id);
-- One owner per community.
CREATE UNIQUE INDEX members_owner ON members (community_id) WHERE role = 'owner';

CREATE TABLE bans (
    community_id TEXT NOT NULL REFERENCES communities (id) ON DELETE CASCADE,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    banned_by    TEXT REFERENCES users (id) ON DELETE SET NULL,
    reason       TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    PRIMARY KEY (community_id, user_id)
) STRICT;

CREATE INDEX bans_user ON bans (user_id);

-- The link is the credential. max_uses 0 is no limit, a NULL expires_at never expires.
CREATE TABLE community_invites (
    code         TEXT PRIMARY KEY,
    community_id TEXT NOT NULL REFERENCES communities (id) ON DELETE CASCADE,
    created_by   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    max_uses     INTEGER NOT NULL DEFAULT 0 CHECK (max_uses >= 0),
    uses         INTEGER NOT NULL DEFAULT 0,
    expires_at   TEXT,
    revoked_at   TEXT,
    created_at   TEXT NOT NULL
) STRICT;

CREATE INDEX community_invites_community ON community_invites (community_id);
CREATE INDEX community_invites_maker ON community_invites (created_by);

-- community_id is NULL later for direct messages.
CREATE TABLE channels (
    id           TEXT PRIMARY KEY,
    community_id TEXT REFERENCES communities (id) ON DELETE CASCADE,
    kind         TEXT NOT NULL CHECK (kind IN ('text', 'voice')),
    name         TEXT NOT NULL,
    position     INTEGER NOT NULL,
    created_at   TEXT NOT NULL
) STRICT;

CREATE INDEX channels_community ON channels (community_id, position);

-- +goose Down
DROP TABLE channels;
DROP TABLE community_invites;
DROP TABLE bans;
DROP TABLE members;
DROP TABLE communities;
