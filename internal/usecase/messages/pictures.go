package messages

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// pictureSends pictures and files per pictureWindow a person: they stay, unlike most of what is sent.
	pictureSends  = 30
	pictureWindow = 10 * time.Minute
	// PictureTime is how long a picture may take to come, FileTime another file: past unsentAfter it goes, as no message
	// came to hold it, so a bucket's time to take it must fit in between.
	PictureTime = 10 * time.Minute
	FileTime    = 45 * time.Minute
	unsentAfter = time.Hour
	// sweepEvery is how often the files no message holds are removed, sweepBatch at a time.
	sweepEvery = time.Minute
	sweepBatch = 500
)

// attach keeps the picture or the file of d for m, being sent by me. It is noted as no message's first, until
// CreateMessage: whatever happens in between, it goes.
func (s *Service) attach(ctx context.Context, me string, m *domain.Message, d Draft) error {
	if err := s.pictureSends.Take(me); err != nil {
		return err
	}
	if err := s.loose.AddLoosePicture(ctx, m.ID, time.Now().Add(unsentAfter)); err != nil {
		return err
	}
	if d.Picture != nil {
		p, err := s.pictures.Save(ctx, m.ID, d.Picture)
		m.Picture = &p
		return err
	}
	size, err := s.pictures.SaveFile(ctx, m.ID, d.File, s.maxFile)
	if domain.IsKind(err, domain.ErrFileTooBig) {
		e := *domain.ErrFileTooBig
		e.Params = map[string]any{"max_mb": s.maxFile >> 20}
		return &e
	}
	m.File = &domain.File{Name: domain.FileName(d.FileName), Size: size}
	return err
}

// MaxFile is how large a file other than a picture may be, in bytes; 0 when none is taken.
func (s *Service) MaxFile() int64 { return s.maxFile }

// Picture is the picture of a message, for whoever reads its channel, and its file.
func (s *Service) Picture(ctx context.Context, me, channelID, id string) (domain.Picture, io.ReadSeekCloser, error) {
	m, _, err := s.message(ctx, me, channelID, id)
	if err == nil && m.Picture == nil {
		err = domain.ErrNotFound
	}
	if err != nil {
		return domain.Picture{}, nil, err
	}
	f, err := s.pictures.Open(ctx, id)
	return *m.Picture, f, err
}

// File is the file of a message, for whoever reads its channel, and what it holds.
func (s *Service) File(ctx context.Context, me, channelID, id string) (domain.File, io.ReadSeekCloser, error) {
	m, _, err := s.message(ctx, me, channelID, id)
	if err == nil && m.File == nil {
		err = domain.ErrNotFound
	}
	if err != nil {
		return domain.File{}, nil, err
	}
	f, err := s.pictures.Open(ctx, id)
	return *m.File, f, err
}

// PreviewPicture is the picture of a message's link preview, for whoever reads its channel, and its file.
func (s *Service) PreviewPicture(ctx context.Context, me, channelID, id string) (domain.Preview, io.ReadSeekCloser, error) {
	m, _, err := s.message(ctx, me, channelID, id)
	if err == nil && (m.Preview == nil || m.Preview.Picture == nil) {
		err = domain.ErrNotFound
	}
	if err != nil {
		return domain.Preview{}, nil, err
	}
	f, err := s.pictures.Open(ctx, m.Preview.PictureID)
	return *m.Preview, f, err
}

// SweepPictures removes the files no message holds any more, or none came to hold. One that can't be is tried again
// the next time.
func (s *Service) SweepPictures(ctx context.Context) error {
	for {
		ids, err := s.loose.LoosePictures(ctx, sweepBatch)
		if err != nil || len(ids) == 0 {
			return err
		}
		for _, id := range ids {
			if err := s.pictures.Remove(ctx, id); err != nil {
				return err
			}
		}
		if err := s.loose.ForgetLoosePictures(ctx, ids); err != nil {
			return err
		}
	}
}

// Run sweeps the pictures and the previews past their time, and reads the links to preview, until ctx ends.
func (s *Service) Run(ctx context.Context, log *slog.Logger) {
	if s.pages != nil {
		for range previewWorkers {
			go s.previewLinks(ctx, log)
		}
	}
	tick := time.NewTicker(sweepEvery)
	defer tick.Stop()
	for {
		if err := errors.Join(s.repo.DropPreviews(ctx), s.SweepPictures(ctx)); err != nil && ctx.Err() == nil {
			log.Warn("removing pictures", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
