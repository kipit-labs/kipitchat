-- +goose Up
-- A message's picture as JSON {type, width, height}; its file is beside the database, under the message's id. Its body
-- may be ''. NULL for a message without one, and once deleted.
ALTER TABLE messages ADD COLUMN picture TEXT;

-- The files no message holds, removed from due_at on. The triggers note a message's when it is emptied or deleted,
-- cascades included (its channel, its community), so no way of deleting one can forget its file.
CREATE TABLE loose_pictures (
    id     TEXT PRIMARY KEY,
    due_at TEXT NOT NULL
) STRICT;

-- +goose StatementBegin
CREATE TRIGGER messages_picture_emptied AFTER UPDATE OF picture ON messages
WHEN old.picture IS NOT NULL AND new.picture IS NULL
BEGIN
    INSERT OR REPLACE INTO loose_pictures (id, due_at) VALUES (old.id, '');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER messages_picture_deleted AFTER DELETE ON messages
WHEN old.picture IS NOT NULL
BEGIN
    INSERT OR REPLACE INTO loose_pictures (id, due_at) VALUES (old.id, '');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER messages_picture_deleted;
DROP TRIGGER messages_picture_emptied;
DROP TABLE loose_pictures;
ALTER TABLE messages DROP COLUMN picture;
