-- +goose Up
-- A message's file other than a picture, as JSON {name, size}; it is where pictures are, under the message's id, and goes
-- by the same notes (loose_pictures). A message has a picture or a file, not both. NULL without one, and once deleted.
ALTER TABLE messages ADD COLUMN file TEXT;

-- +goose StatementBegin
CREATE TRIGGER messages_file_emptied AFTER UPDATE OF file ON messages
WHEN old.file IS NOT NULL AND new.file IS NULL
BEGIN
    INSERT OR REPLACE INTO loose_pictures (id, due_at) VALUES (old.id, '');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER messages_file_deleted AFTER DELETE ON messages
WHEN old.file IS NOT NULL
BEGIN
    INSERT OR REPLACE INTO loose_pictures (id, due_at) VALUES (old.id, '');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER messages_file_deleted;
DROP TRIGGER messages_file_emptied;
ALTER TABLE messages DROP COLUMN file;
