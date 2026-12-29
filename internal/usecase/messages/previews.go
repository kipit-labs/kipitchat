package messages

import (
	"context"
	"log/slog"
	"time"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
)

const (
	// previews links per previewWindow a person get a preview: past them, their messages go without.
	previews      = 10
	previewWindow = time.Minute
	// previewWorkers pages are read at once, everyone's together, and previewQueue wait: past them, no preview.
	previewWorkers = 4
	previewQueue   = 64
	// pageTime is how long a page may take, and its picture.
	pageTime = 5 * time.Second
	// previewLife is how long a preview is kept: the page may have changed since, and most are read within days.
	previewLife = 30 * 24 * time.Hour
	// A preview's picture is minPreviewSide pixels a side at least, less being a tracker's or an icon, and
	// maxPreviewPixels at most, which is what a browser needs memory for.
	minPreviewSide   = 32
	maxPreviewPixels = 16_000_000
)

// PreviewLinks turns link previews on: pages reads what is linked to, and tell says a message has its preview. Before Run.
func (s *Service) PreviewLinks(pages domain.PageReader, tell func(domain.Message, domain.Preview)) {
	s.pages, s.tellPreview, s.previewing = pages, tell, make(chan domain.Message, previewQueue)
}

// Preview has the link the write that returned m gave it (m.Link) read, later: call it once the others have the message.
func (s *Service) Preview(m domain.Message) {
	if s.pages == nil || m.Link == "" || s.previewed.Take(m.AuthorID) != nil {
		return
	}
	select {
	case s.previewing <- m:
	default:
	}
}

// previewLinks reads the links waiting, until ctx ends. A page that can't be read is no one's fault here and shows
// nothing: only the store failing is logged.
func (s *Service) previewLinks(ctx context.Context, log *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-s.previewing:
			if err := s.preview(ctx, m); err != nil && !domain.IsKind(err, domain.ErrNotFound) && ctx.Err() == nil {
				log.Warn("saving a link's preview", "err", err)
			}
		}
	}
}

func (s *Service) preview(ctx context.Context, m domain.Message) error {
	p, ok := s.read(ctx, m.Link)
	if !ok {
		return nil
	}
	if err := s.repo.SavePreview(ctx, m, p, time.Now().Add(previewLife)); err != nil {
		return err
	}
	s.tellPreview(m, p)
	return nil
}

// read is the preview of link, if its page can be read.
func (s *Service) read(ctx context.Context, link string) (domain.Preview, bool) {
	reading, cancel := context.WithTimeout(ctx, pageTime)
	defer cancel()
	page, err := s.pages.Page(reading, link)
	p := domain.Preview{URL: link, Site: page.Site, Title: page.Title, Text: page.Text}
	if err == nil && page.Picture != "" {
		p.Picture, p.PictureID = s.previewPicture(ctx, page.Picture)
	}
	return p, err == nil
}

// previewPicture keeps the picture at link, as a message's: without what its file says beside it. None when it can't be
// had; what was kept of it is loose, and goes.
func (s *Service) previewPicture(ctx context.Context, link string) (*domain.Picture, string) {
	ctx, cancel := context.WithTimeout(ctx, pageTime)
	defer cancel()
	f, err := s.pages.Picture(ctx, link)
	if err != nil {
		return nil, ""
	}
	defer f.Close()
	id := ids.New()
	if err := s.loose.AddLoosePicture(ctx, id, time.Now().Add(unsentAfter)); err != nil {
		return nil, ""
	}
	p, err := s.pictures.Save(ctx, id, f)
	if err != nil || min(p.Width, p.Height) < minPreviewSide || p.Width*p.Height > maxPreviewPixels {
		return nil, ""
	}
	return &p, id
}

// RemovePreview takes the preview of a message of mine away, for everyone; an edit that keeps its link doesn't bring it
// back.
func (s *Service) RemovePreview(ctx context.Context, me, channelID, id string) (domain.Message, error) {
	m, _, err := s.message(ctx, me, channelID, id)
	if err == nil && m.AuthorID != me {
		err = communities.ErrNotAllowed
	}
	if err == nil {
		err = s.repo.RemovePreview(ctx, channelID, id, me)
	}
	return m, err
}
