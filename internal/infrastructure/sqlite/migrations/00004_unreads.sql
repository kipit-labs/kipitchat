-- +goose Up
-- Unreads and push (phase 4). The user columns have no cascade: every way an account goes erases its rows first
-- (eraseUser), so a deletion that forgets fails. Leaving a community, a kick or a ban forgets them there (forgetIn).

-- Who a message mentions: its @names, @everyone from an admin or the owner, and the author of the message it replies
-- to; never its author, only members. channel_id is the message's, so a channel's count is one index range.
CREATE TABLE mentions (
    user_id    TEXT NOT NULL REFERENCES users (id),
    channel_id TEXT NOT NULL,
    message_id TEXT NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, channel_id, message_id)
) STRICT;

CREATE INDEX mentions_message ON mentions (message_id);

-- The last message a person read in a channel: the ones after it are unread. It only moves forward.
CREATE TABLE read_states (
    user_id      TEXT NOT NULL REFERENCES users (id),
    channel_id   TEXT NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    last_read_id TEXT NOT NULL,
    PRIMARY KEY (user_id, channel_id)
) STRICT;

CREATE INDEX read_states_channel ON read_states (channel_id);

-- What a channel pushes to a person, over their community's level (members.notify). No row: the community's.
CREATE TABLE notify_prefs (
    user_id    TEXT NOT NULL REFERENCES users (id),
    channel_id TEXT NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    level      TEXT NOT NULL CHECK (level IN ('all', 'mentions', 'none')),
    PRIMARY KEY (user_id, channel_id)
) STRICT;

CREATE INDEX notify_prefs_channel ON notify_prefs (channel_id);

-- What a community pushes to a member: it goes with the membership.
ALTER TABLE members ADD COLUMN notify TEXT NOT NULL DEFAULT 'mentions' CHECK (notify IN ('all', 'mentions', 'none'));

-- Browsers that get a person's pushes, as kipitfit's: p256dh and auth are the keys the browser decrypts with. An
-- endpoint is one browser and moves to whoever subscribes on it. session_id is the session that subscribed it: the
-- browser gets pushes only while that session lasts, so signing out of a shared device stops them.
CREATE TABLE push_subscriptions (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id),
    session_id TEXT NOT NULL,
    name       TEXT NOT NULL,
    endpoint   TEXT NOT NULL UNIQUE,
    p256dh     TEXT NOT NULL,
    auth       TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT;

CREATE INDEX push_subscriptions_user ON push_subscriptions (user_id, created_at);

-- +goose Down
DROP TABLE push_subscriptions;
ALTER TABLE members DROP COLUMN notify;
DROP TABLE notify_prefs;
DROP TABLE read_states;
DROP TABLE mentions;
