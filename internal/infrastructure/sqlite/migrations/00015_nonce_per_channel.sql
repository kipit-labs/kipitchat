-- +goose Up
-- A nonce is its author's key in one channel, no longer across them: elsewhere, it told whether the channel it was used in
-- still exists. The author comes first, as whatever looks someone's messages up reads this index.
DROP INDEX messages_nonce;
CREATE UNIQUE INDEX messages_nonce ON messages (author_id, channel_id, nonce);

-- +goose Down
-- One nonce used in two channels: the oldest message keeps it, the others get one longer than any a client may send.
UPDATE messages SET nonce = hex(randomblob(40)) WHERE author_id IS NOT NULL
    AND seq NOT IN (SELECT min(seq) FROM messages GROUP BY author_id, nonce);
DROP INDEX messages_nonce;
CREATE UNIQUE INDEX messages_nonce ON messages (author_id, nonce);
