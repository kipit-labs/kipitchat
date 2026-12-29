-- +goose Up
-- A nonce is its author's key in one channel, no longer across them: elsewhere, it told whether the channel it was used in
-- still exists. The author comes first, as whatever looks someone's messages up reads this index.
DROP INDEX messages_nonce;
CREATE UNIQUE INDEX messages_nonce ON messages (author_id, channel_id, nonce);

-- +goose Down
-- One nonce used in two channels: the oldest message keeps it.
UPDATE messages SET nonce = id WHERE EXISTS (
    SELECT 1 FROM messages AS o WHERE o.author_id = messages.author_id AND o.nonce = messages.nonce AND o.seq < messages.seq);
DROP INDEX messages_nonce;
CREATE UNIQUE INDEX messages_nonce ON messages (author_id, nonce);
