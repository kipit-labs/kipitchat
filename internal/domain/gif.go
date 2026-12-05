package domain

import (
	"context"
	"io"
)

// GIF is a GIF of the provider's, as a message holds it: the provider's slug names it, and the server finds its media
// from it, so a message can only ever show the provider's GIFs. Width and Height are its shown size, which keeps
// its aspect ratio; Title describes it.
type GIF struct {
	Slug   string `json:"slug"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Title  string `json:"title"`
}

// GIF media files: the GIF animated and its first frame, small (the picker's) and medium (a message's).
const (
	GIFSmall       = "sm.webp"
	GIFSmallStill  = "sm.jpg"
	GIFMedium      = "md.webp"
	GIFMediumStill = "md.jpg"
)

// GIFFile says whether file is one of the GIF media files.
func GIFFile(file string) bool {
	return file == GIFSmall || file == GIFSmallStill || file == GIFMedium || file == GIFMediumStill
}

// GIFMedia is a GIF file on its way from the provider: Body streams it, at most Size bytes (-1 when unknown).
type GIFMedia struct {
	Body io.ReadCloser
	Type string
	Size int64
}

// GIFProvider is the GIF search kipitchat goes through, on the server only: browsers never reach it.
type GIFProvider interface {
	// Search is a page (from 1) of the GIFs matching q, the trending ones for "".
	Search(ctx context.Context, q string, page int) ([]GIF, error)
	// GIF is the GIF slug names: ErrNotFound when there is none.
	GIF(ctx context.Context, slug string) (GIF, error)
	// Media streams one of the GIF's files (GIFFile): ErrNotFound when it has none.
	Media(ctx context.Context, slug, file string) (GIFMedia, error)
}
