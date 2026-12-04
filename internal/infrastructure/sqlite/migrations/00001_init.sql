-- +goose Up
-- The accounts module's tables (kipitid/accounts), as kipitfit keeps them; kipitchat's own come with each phase.
CREATE TABLE users (
    id                TEXT PRIMARY KEY,
    -- NULL for a person a provider's sync makes, who never signed in.
    email             TEXT UNIQUE,
    email_verified_at TEXT,
    name              TEXT NOT NULL DEFAULT '',
    username          TEXT,
    password_hash     TEXT NOT NULL,
    -- '' until picked: the app follows the browser.
    language          TEXT NOT NULL DEFAULT '' CHECK (language IN ('', 'en', 'fr')),
    banned_at         TEXT,
    ban_reason        TEXT NOT NULL DEFAULT '',
    totp_secret       TEXT NOT NULL DEFAULT '',
    totp_step         INTEGER NOT NULL DEFAULT 0,
    -- The home provider made or linked the account: it owes kipitid a link, should the provider be kipitid.
    link_owed         INTEGER NOT NULL DEFAULT 0 CHECK (link_owed IN (0, 1)),
    -- kipitid's last sign-out everywhere of the user (NULL for none) and its ban, from its sync: the sign-ins it made
    -- before either start no session here.
    sessions_revoked_at TEXT,
    kipitid_banned    INTEGER NOT NULL DEFAULT 0 CHECK (kipitid_banned IN (0, 1)),
    created_at        TEXT NOT NULL
) STRICT;

CREATE UNIQUE INDEX users_username ON users (username) WHERE username IS NOT NULL;

-- A username stays with the account that held it, after a rename or its deletion too.
CREATE TABLE usernames (
    name       TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL,
    claimed_at TEXT NOT NULL
) STRICT;

CREATE TABLE user_groups (
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    -- The home provider made this admin: it may take it away again.
    by_provider INTEGER NOT NULL DEFAULT 0 CHECK (by_provider IN (0, 1)),
    PRIMARY KEY (user_id, name)
) STRICT;

CREATE TABLE sessions (
    id           TEXT PRIMARY KEY,
    token_hash   TEXT NOT NULL UNIQUE,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    user_agent   TEXT NOT NULL DEFAULT '',
    ip           TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    last_used_at TEXT NOT NULL,
    expires_at   TEXT NOT NULL,
    amr          TEXT NOT NULL DEFAULT '',
    mfa_at       TEXT,
    confirmed_at TEXT,
    id_token     TEXT NOT NULL DEFAULT '',
    sid          TEXT NOT NULL DEFAULT '',
    admin        INTEGER NOT NULL DEFAULT 0 CHECK (admin IN (0, 1))
) STRICT;

CREATE INDEX sessions_user_id ON sessions (user_id);

-- The instance's sign-up invites, not a community's.
CREATE TABLE invites (
    id         TEXT PRIMARY KEY,
    token_hash TEXT NOT NULL UNIQUE,
    email      TEXT NOT NULL,
    created_by TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    used_at    TEXT,
    emailed    INTEGER NOT NULL DEFAULT 0,
    opened_at  TEXT
) STRICT;

CREATE TABLE signups (
    token_hash    TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    username      TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    expires_at    TEXT NOT NULL
) STRICT;

CREATE TABLE password_resets (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    recovery   INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX password_resets_user ON password_resets (user_id);

CREATE TABLE passkeys (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    credential_id TEXT NOT NULL UNIQUE,
    credential    TEXT NOT NULL,
    synced        INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL,
    last_used_at  TEXT
) STRICT;

CREATE INDEX passkeys_user ON passkeys (user_id);

CREATE TABLE recovery_codes (
    user_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash TEXT NOT NULL,
    PRIMARY KEY (user_id, code_hash)
) STRICT;

CREATE TABLE identities (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    issuer       TEXT NOT NULL,
    subject      TEXT NOT NULL,
    -- What the provider last said, for the person to tell their identities apart; never trusted.
    email        TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    last_used_at TEXT,
    UNIQUE (issuer, subject)
) STRICT;

CREATE INDEX identities_user_id ON identities (user_id);

-- Keeps the email, not the account: it outlives a deletion.
CREATE TABLE audit_events (
    id         TEXT PRIMARY KEY,
    at         TEXT NOT NULL,
    kind       TEXT NOT NULL,
    email      TEXT NOT NULL DEFAULT '',
    actor      TEXT NOT NULL DEFAULT '',
    ip         TEXT NOT NULL DEFAULT '',
    net        TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    detail     TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX audit_events_email_kind_at ON audit_events (email, kind, at);
CREATE INDEX audit_events_kind ON audit_events (kind, id);
CREATE INDEX audit_events_net ON audit_events (net, id);
CREATE INDEX audit_events_email_nocase ON audit_events (email COLLATE NOCASE, id);
CREATE INDEX audit_events_actor_nocase ON audit_events (actor COLLATE NOCASE, id);

-- The server's own values, such as the key signing device cookies and kipitid's sync cursor.
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;

-- +goose Down
DROP TABLE settings;
DROP TABLE audit_events;
DROP TABLE identities;
DROP TABLE recovery_codes;
DROP TABLE passkeys;
DROP TABLE password_resets;
DROP TABLE signups;
DROP TABLE invites;
DROP TABLE sessions;
DROP TABLE user_groups;
DROP TABLE usernames;
DROP TABLE users;
