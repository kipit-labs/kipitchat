-- +goose Up
-- A GIF message: the provider's GIF as JSON {slug, width, height, title}, found by the server from the slug the
-- sender picked; its body is ''. NULL for a text message, and once deleted.
ALTER TABLE messages ADD COLUMN gif TEXT;

-- +goose Down
ALTER TABLE messages DROP COLUMN gif;
