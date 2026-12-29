package domain

import (
	"context"
	"io"
	"time"
)

// What a picture may be, at most: the bytes of its file as sent, and its size once decoded, which is what a browser
// needs memory for.
const (
	MaxPictureBytes  = 10 << 20
	MaxPictureSide   = 12_000
	MaxPicturePixels = 50_000_000
)

var (
	ErrInvalidPicture = Coded(ErrInvalid, "invalid_picture", "a picture is a whole JPEG, PNG, WebP or GIF file")
	// The translations of these two say the limits above: change them together.
	ErrPictureTooBig   = Coded(ErrInvalid, "picture_too_big", "a picture is 10 MB at most")
	ErrPictureTooLarge = Coded(ErrInvalid, "picture_too_large", "a picture is 50 megapixels and 12000 pixels a side at most")
)

// Picture is a message's picture: its file is kept under the message's id. Type is its media type, one of JPEG, PNG,
// WebP and GIF, and Width and Height the size it shows at, all read from its bytes, never the client's word.
type Picture struct {
	Type   string `json:"type"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// PictureStore keeps the messages' files, pictures and others, each under the id of its message. Saving one answers
// ErrDiskFull when it would leave the disk too little room.
type PictureStore interface {
	// Save keeps the picture r streams, without what its file says beside the picture (where and when it was taken, with
	// what, by whom): ErrInvalidPicture, ErrPictureTooBig or ErrPictureTooLarge when it can't be one.
	Save(ctx context.Context, id string, r io.Reader) (Picture, error)
	// SaveFile keeps the file r streams as it is and returns its size: ErrFileTooBig past limit bytes.
	SaveFile(ctx context.Context, id string, r io.Reader, limit int64) (int64, error)
	// Open is the file of message id, to read while ctx lasts: ErrNotFound when there is none.
	Open(ctx context.Context, id string) (io.ReadSeekCloser, error)
	// Remove deletes the file of message id, if there is one.
	Remove(ctx context.Context, id string) error
}

// PictureRepository keeps which files no message holds, for them to be removed: those of messages that went, whatever
// deleted them (the database's own triggers write them), and those being sent, until their message is saved.
type PictureRepository interface {
	// AddLoosePicture notes the file of message id, a picture or another, before it is written: CreateMessage takes the note away, else the
	// file is to go from due on.
	AddLoosePicture(ctx context.Context, id string, due time.Time) error
	// LoosePictures are the files to remove by now, limit at most.
	LoosePictures(ctx context.Context, limit int) ([]string, error)
	// ForgetLoosePictures takes away the notes of files removed.
	ForgetLoosePictures(ctx context.Context, ids []string) error
}
