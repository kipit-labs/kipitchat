-- +goose Up
-- The messages' words, for search. The index holds no text of its own (content=''), so it is told what a body was to
-- take it out; secure-delete has the words leave the file then, rather than whenever segments merge.
-- seq is a message's rowid in the index, in the order sent: SQLite's own rowids change with a VACUUM (the backup's).
ALTER TABLE messages ADD COLUMN seq INTEGER;
UPDATE messages SET seq = o.n FROM (SELECT id, row_number() OVER (ORDER BY id) AS n FROM messages) AS o WHERE o.id = messages.id;
CREATE UNIQUE INDEX messages_seq ON messages (seq);

CREATE VIRTUAL TABLE messages_fts USING fts5(body, content='', tokenize="unicode61 remove_diacritics 2");
INSERT INTO messages_fts (messages_fts, rank) VALUES ('secure-delete', 1);
INSERT INTO messages_fts (rowid, body) SELECT seq, body FROM messages WHERE body != '' ORDER BY seq;

-- Triggers, so that no way of writing, emptying or deleting a message can forget its words, cascades included.
-- +goose StatementBegin
CREATE TRIGGER messages_search_added AFTER INSERT ON messages
BEGIN
    UPDATE messages SET seq = (SELECT coalesce(max(seq), 0) + 1 FROM messages) WHERE id = new.id;
    INSERT INTO messages_fts (rowid, body) SELECT seq, body FROM messages WHERE id = new.id AND body != '';
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER messages_search_changed AFTER UPDATE OF body ON messages WHEN old.body != new.body
BEGIN
    INSERT INTO messages_fts (messages_fts, rowid, body) SELECT 'delete', old.seq, old.body WHERE old.body != '';
    INSERT INTO messages_fts (rowid, body) SELECT new.seq, new.body WHERE new.body != '';
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER messages_search_deleted AFTER DELETE ON messages WHEN old.body != ''
BEGIN
    INSERT INTO messages_fts (messages_fts, rowid, body) VALUES ('delete', old.seq, old.body);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER messages_search_deleted;
DROP TRIGGER messages_search_changed;
DROP TRIGGER messages_search_added;
DROP TABLE messages_fts;
DROP INDEX messages_seq;
ALTER TABLE messages DROP COLUMN seq;
