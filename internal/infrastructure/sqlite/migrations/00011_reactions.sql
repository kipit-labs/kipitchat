-- +goose Up
-- Who reacted to a message, with which emoji.
CREATE TABLE reactions (
    message_id TEXT NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    -- No cascade, as mentions: a deletion of the user that forgets their reactions (dropOwnRows) fails.
    user_id    TEXT NOT NULL REFERENCES users (id),
    emoji      TEXT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (message_id, user_id, emoji)
) STRICT, WITHOUT ROWID;
CREATE INDEX reactions_user ON reactions (user_id);

-- A deleted message keeps its row, so the cascade doesn't run: whatever empties one takes its reactions.
-- +goose StatementBegin
CREATE TRIGGER messages_reactions_gone AFTER UPDATE OF deleted_at ON messages WHEN new.deleted_at IS NOT NULL
BEGIN
    DELETE FROM reactions WHERE message_id = new.id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER messages_reactions_gone;
DROP TABLE reactions;
