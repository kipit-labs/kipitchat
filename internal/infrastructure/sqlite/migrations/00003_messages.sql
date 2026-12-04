-- +goose Up
-- Messages (phase 3). Ids are ULIDs the server makes: they order the messages.
CREATE TABLE messages (
    id         TEXT PRIMARY KEY,
    channel_id TEXT NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    -- NULL once the author's account is deleted, which empties their messages first (eraseMessagesOf): no cascade, so a
    -- deletion that forgets fails. Checked at commit, so leaving kipitchat (LeaveUser deletes the user and makes them
    -- again with the same id) keeps them.
    author_id  TEXT REFERENCES users (id) DEFERRABLE INITIALLY DEFERRED,
    -- The sender's key for the message: sending again with it gives the same message.
    nonce      TEXT NOT NULL,
    -- '' once deleted: the row stays, so replies still point somewhere.
    body       TEXT NOT NULL,
    -- A message of the same channel; messages go only with their channel, replies included.
    reply_to   TEXT REFERENCES messages (id),
    created_at TEXT NOT NULL,
    edited_at  TEXT,
    deleted_at TEXT
) STRICT;

CREATE INDEX messages_channel ON messages (channel_id, id);
CREATE UNIQUE INDEX messages_nonce ON messages (author_id, nonce);
CREATE INDEX messages_reply_to ON messages (reply_to) WHERE reply_to IS NOT NULL;

-- +goose Down
DROP TABLE messages;
