-- +goose Up
-- What the page a message links to says of itself, as JSON {url, site, title, text, picture, picture_id}, until due_at.
-- Its picture's file is with the messages', under picture_id.
CREATE TABLE previews (
    message_id TEXT PRIMARY KEY REFERENCES messages (id) ON DELETE CASCADE,
    preview    TEXT NOT NULL,
    picture_id TEXT,
    due_at     TEXT NOT NULL
) STRICT;
CREATE INDEX previews_due ON previews (due_at);

-- A deleted message keeps its row, so the cascade doesn't run: whatever empties one takes its preview.
-- +goose StatementBegin
CREATE TRIGGER messages_preview_gone AFTER UPDATE OF deleted_at ON messages WHEN new.deleted_at IS NOT NULL
BEGIN
    DELETE FROM previews WHERE message_id = new.id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER previews_picture_gone AFTER DELETE ON previews WHEN old.picture_id IS NOT NULL
BEGIN
    INSERT OR REPLACE INTO loose_pictures (id, due_at) VALUES (old.picture_id, '');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER messages_preview_gone;
DROP TRIGGER previews_picture_gone;
DROP TABLE previews;
