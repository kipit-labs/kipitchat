package domain

import (
	"context"
	"io"
	"time"
)

// Preview is what a page says of itself, under the message with a link to it. All of it is the page's word but Site, the
// host that answered.
type Preview struct {
	// URL is the link, as in the message.
	URL   string `json:"url"`
	Site  string `json:"site"`
	Title string `json:"title"`
	Text  string `json:"text"`
	// Picture is nil without one; PictureID is what its file is kept under.
	Picture   *Picture `json:"picture"`
	PictureID string   `json:"picture_id"`
}

// Page is what a page says of itself: its host, title, text and the URL of its picture, the last two "" without one.
type Page struct{ Site, Title, Text, Picture string }

// PageReader reads pages people link to. It reaches public addresses only, whatever the link, a redirect or a name says.
type PageReader interface {
	// Page is what the page at link says of itself: an error when it isn't a page, or has no title.
	Page(ctx context.Context, link string) (Page, error)
	// Picture is the file at link, while ctx lasts, cut with an error past the size a preview's picture may have.
	Picture(ctx context.Context, link string) (io.ReadCloser, error)
}

// PreviewRepository keeps the messages' previews.
type PreviewRepository interface {
	// SavePreview gives message m its preview until due, its picture's file no longer loose: ErrNotFound when the
	// message is gone, or its body no longer m's.
	SavePreview(ctx context.Context, m Message, p Preview, due time.Time) error
	// RemovePreview has by, its author, take the message's preview away, in the channel still or just taken out: ErrNotFound when it has none.
	RemovePreview(ctx context.Context, channelID, id, by string) error
	// DropPreviews removes the previews due by now.
	DropPreviews(ctx context.Context) error
}
