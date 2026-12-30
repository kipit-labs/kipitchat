-- +goose Up
-- Whether the message is a call of its author's that the other person of the conversation missed; its body is ''.
-- 0 for any other, and once deleted.
ALTER TABLE messages ADD COLUMN missed_call INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE messages DROP COLUMN missed_call;
