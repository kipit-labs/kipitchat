// Package messages holds the rules of a text channel's messages: those in the channel read and send them, their
// author edits them, the author or an admin deletes them. In a private conversation, its two people do, writing only
// while friends, and neither deletes the other's.
package messages

import (
	"context"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/directs"
	"github.com/kipit-labs/kipitchat/internal/usecase/gifs"
	"github.com/kipit-labs/kipitchat/internal/usecase/limit"
)

const (
	// MaxBody is the longest message, in characters.
	MaxBody = 4000
	// MaxMentions is how many people a message mentions at most, by name: the names past it neither count nor push.
	// @everyone, from those who may, is not capped.
	MaxMentions = 20
	// PageSize is how many messages a page of history holds.
	PageSize = 50
	// maxNonce is the longest nonce, in bytes: a client's ULID or UUID fits.
	maxNonce = 64
	// sends per sendWindow, per person and channel; allSends across their channels.
	sends      = 5
	allSends   = 10
	sendWindow = 5 * time.Second
)

var ErrInvalidBody = domain.Coded(domain.ErrInvalid, "invalid_message", "a message is 1 to 4000 characters")

// Service runs the messages' rules for the signed-in user, me in every call. A channel I'm not in is
// not found, and so is a message under a channel it isn't in.
type Service struct {
	repo        domain.MessageRepository
	reads       domain.ReadRepository
	channels    domain.ChannelRepository
	communities *communities.Service
	directs     *directs.Service
	gifs        *gifs.Service
	pictures    domain.PictureStore
	loose       domain.PictureRepository
	sends       *limit.Limiter
	allSends    *limit.Limiter
	searches    *limit.Limiter
	reacts      *limit.Limiter
	// pictureSends counts the messages with a picture or a file, beside the two others.
	pictureSends *limit.Limiter
	// maxFile is how large a file other than a picture may be, in bytes; 0 takes none.
	maxFile int64
	// pages reads what messages link to, nil with link previews off; previewing are those waiting for it.
	pages       domain.PageReader
	previewing  chan domain.Message
	tellPreview func(domain.Message, domain.Preview)
	previewed   *limit.Limiter
}

func NewService(repo domain.MessageRepository, reads domain.ReadRepository, channels domain.ChannelRepository,
	c *communities.Service, d *directs.Service, g *gifs.Service, pictures domain.PictureStore, loose domain.PictureRepository, maxFile int64,
) *Service {
	return &Service{repo: repo, reads: reads, channels: channels, communities: c, directs: d, gifs: g, pictures: pictures, loose: loose, maxFile: maxFile,
		sends:    limit.New(sends, sendWindow),
		searches: limit.New(searches, time.Minute),
		reacts:   limit.New(reacts, reactWindow),
		allSends: limit.New(allSends, sendWindow), pictureSends: limit.New(pictureSends, pictureWindow),
		previewed: limit.New(previews, previewWindow)}
}

// channel is the text channel id and me in its community, a plain member in a private conversation: not found when I'm
// not in it, or for a voice channel, which has no messages.
func (s *Service) channel(ctx context.Context, me, id string) (domain.Channel, domain.Member, error) {
	c, err := s.channels.Channel(ctx, me, id)
	if err != nil {
		return c, domain.Member{}, err
	}
	if c.CommunityID == "" {
		_, err := s.directs.Get(ctx, me, id)
		return c, domain.Member{UserID: me, Role: domain.RoleMember}, err
	}
	m, err := s.communities.Member(ctx, me, c.CommunityID)
	if err == nil && c.Kind != domain.ChannelText {
		err = domain.ErrNotFound
	}
	return c, m, err
}

// mayWrite is nil when me, in the channel, may write there: in a private conversation, while the two are friends.
func (s *Service) mayWrite(ctx context.Context, me domain.Member, channelID string) error {
	if me.CommunityID != "" {
		return nil
	}
	return s.directs.Write(ctx, me.UserID, channelID)
}

// body is b trimmed, if it is a valid message: only one with a picture or a file may say nothing.
func body(b string, attached bool) (string, error) {
	b = strings.TrimSpace(b)
	if b == "" && !attached || utf8.RuneCountInString(b) > MaxBody {
		return "", ErrInvalidBody
	}
	return b, nil
}

// Draft is a message to send: a body, a picture or a file with or without one, or a GIF of the provider's by its slug, alone. Nonce is the client's key
// for it in the channel: sending again with it, after a network failure, gives the message sent rather than a second one.
type Draft struct {
	Nonce   string `json:"nonce"`
	Body    string `json:"body"`
	GIF     string `json:"gif"`
	ReplyTo string `json:"reply_to"`
	// Picture is the picture's file as it comes, read only once the message may be sent.
	Picture io.Reader `json:"-"`
	// File is, as Picture, another file as it comes, and FileName its name as the sender's system has it.
	File     io.Reader `json:"-"`
	FileName string    `json:"-"`
}

// Send posts d in the channel, replying to a message of the same channel that isn't deleted. created is false when d
// was sent before, with its nonce. Each person sends up to 5 messages per 5 seconds in a channel, 10 in all. A GIF
// is found at the provider from its slug, which gives its size: the client's word is never taken for it.
func (s *Service) Send(ctx context.Context, me, channelID string, d Draft) (m domain.Message, created bool, err error) {
	_, member, err := s.channel(ctx, me, channelID)
	if err == nil {
		err = s.mayWrite(ctx, member, channelID)
	}
	if err != nil {
		return m, false, err
	}
	attached := d.Picture != nil || d.File != nil
	if d.File != nil && s.maxFile == 0 {
		return m, false, domain.ErrFilesOff
	}
	if d.GIF != "" {
		if strings.TrimSpace(d.Body) != "" || attached {
			return m, false, ErrInvalidBody
		}
		d.Body = ""
	} else if d.Body, err = body(d.Body, attached); err != nil {
		return m, false, err
	}
	if d.Nonce == "" || len(d.Nonce) > maxNonce {
		return m, false, domain.ErrInvalid
	}
	if sent, err := s.repo.MessageByNonce(ctx, me, channelID, d.Nonce); err == nil || !domain.IsKind(err, domain.ErrNotFound) {
		return sent, false, err
	}
	m = domain.Message{ID: ids.New(), ChannelID: channelID, AuthorID: me, Nonce: d.Nonce, Body: d.Body}
	replyAuthor := ""
	if d.ReplyTo != "" {
		r, err := s.repo.Message(ctx, me, channelID, d.ReplyTo)
		if err == nil && r.DeletedAt != nil {
			err = domain.ErrNotFound
		}
		if err != nil {
			return domain.Message{}, false, err
		}
		m.ReplyTo = &domain.Reply{ID: r.ID}
		replyAuthor = r.AuthorID
	}
	mentioned, err := s.mentioned(ctx, member, d.Body, replyAuthor)
	if err != nil {
		return domain.Message{}, false, err
	}
	// Before the sends are counted: a provider down uses none of them (looking a GIF up counts as a search).
	if d.GIF != "" {
		g, err := s.gifs.GIF(ctx, me, d.GIF)
		if err != nil {
			return domain.Message{}, false, err
		}
		m.GIF = &g
	}
	if err := s.allSends.Take(me); err != nil {
		return domain.Message{}, false, err
	}
	if err := s.sends.Take(me + " " + channelID); err != nil {
		return domain.Message{}, false, err
	}
	if attached {
		if err := s.attach(ctx, me, &m, d); err != nil {
			return domain.Message{}, false, err
		}
	}
	mentioned, err = s.repo.CreateMessage(ctx, m, mentioned)
	if domain.IsKind(err, domain.ErrConflict) { // sent meanwhile
		sent, err := s.repo.MessageByNonce(ctx, me, channelID, d.Nonce)
		return sent, false, err
	} else if err != nil {
		return domain.Message{}, false, err
	}
	m, err = s.saved(ctx, channelID, m.ID)
	m.Mentioned, m.Link = mentioned, Link(m.Body)
	return m, err == nil, err
}

// Missed leaves a trace of a call of me's the other person of the conversation missed: a message with no text.
func (s *Service) Missed(ctx context.Context, me, channelID string) (domain.Message, error) {
	if err := s.directs.Write(ctx, me, channelID); err != nil {
		return domain.Message{}, err
	}
	id := ids.New()
	if _, err := s.repo.CreateMessage(ctx, domain.Message{ID: id, ChannelID: channelID, AuthorID: me, Nonce: id, MissedCall: true}, nil); err != nil {
		return domain.Message{}, err
	}
	return s.saved(ctx, channelID, id)
}

// saved is the message a write of mine just saved: the channel is told of it even if I was taken out, or my client went
// away, meanwhile.
func (s *Service) saved(ctx context.Context, channelID, id string) (domain.Message, error) {
	return s.repo.SavedMessage(context.WithoutCancel(ctx), channelID, id)
}

// MayAnswer is nil when me is in the channel still, so may be answered with what Send or Edit gave to tell it. Asked
// once that was read, it covers all of it: the message replied to and the reactions may be newer than my way out.
func (s *Service) MayAnswer(ctx context.Context, me, channelID string) error {
	_, _, err := s.channel(ctx, me, channelID)
	return err
}

// message is the message id of the channel, not deleted, and me in its community.
func (s *Service) message(ctx context.Context, me, channelID, id string) (domain.Message, domain.Member, error) {
	_, member, err := s.channel(ctx, me, channelID)
	if err != nil {
		return domain.Message{}, member, err
	}
	m, err := s.repo.Message(ctx, me, channelID, id)
	if err == nil && m.DeletedAt != nil {
		err = domain.ErrNotFound
	}
	return m, member, err
}

// Edit changes the body of a message of mine, and who it mentions.
func (s *Service) Edit(ctx context.Context, me, channelID, id, b string) (domain.Message, error) {
	m, member, err := s.message(ctx, me, channelID, id)
	if err != nil {
		return m, err
	}
	if m.AuthorID != me {
		return domain.Message{}, communities.ErrNotAllowed
	}
	if err := s.mayWrite(ctx, member, channelID); err != nil {
		return domain.Message{}, err
	}
	if m.GIF != nil || m.MissedCall { // no text to edit
		return domain.Message{}, domain.ErrInvalid
	}
	if b, err = body(b, m.Picture != nil || m.File != nil); err != nil {
		return domain.Message{}, err
	}
	replyAuthor := ""
	if m.ReplyTo != nil {
		replyAuthor = m.ReplyTo.AuthorID
	}
	mentioned, err := s.mentioned(ctx, member, b, replyAuthor)
	if err != nil {
		return domain.Message{}, err
	}
	added, removed, err := s.repo.EditMessage(ctx, channelID, id, me, b, mentioned)
	if err != nil {
		return domain.Message{}, err
	}
	link := Link(b)
	if link == Link(m.Body) { // its preview stays, or stays away once removed
		link = ""
	} else if err := s.repo.RemovePreview(context.WithoutCancel(ctx), channelID, id, me); err != nil && !domain.IsKind(err, domain.ErrNotFound) {
		return domain.Message{}, err
	}
	m, err = s.saved(ctx, channelID, id)
	m.Mentioned, m.Unmentioned, m.Link = added, removed, link
	return m, err
}

// Delete empties a message: mine, or anyone's for an admin. The message returned is the one deleted, its body gone.
func (s *Service) Delete(ctx context.Context, me, channelID, id string) (domain.Message, error) {
	m, member, err := s.message(ctx, me, channelID, id)
	if err != nil {
		return m, err
	}
	if m.AuthorID != me && !domain.Can(member, domain.DeleteMessages) {
		return domain.Message{}, communities.ErrNotAllowed
	}
	removed, err := s.repo.DeleteMessage(ctx, channelID, id, me)
	if err != nil {
		return domain.Message{}, err
	}
	m.Body, m.Unmentioned = "", removed
	return m, nil
}

// History is a page of the channel's messages, oldest first: the newest, those before the message before, or those
// after the message after.
func (s *Service) History(ctx context.Context, me, channelID, before, after string) ([]domain.Message, error) {
	if before != "" && after != "" {
		return nil, domain.ErrInvalid
	}
	if _, _, err := s.channel(ctx, me, channelID); err != nil {
		return nil, err
	}
	return s.repo.Messages(ctx, me, channelID, before, after, PageSize)
}

// mentioned are the members body mentions (Mentions) by their handle, MaxMentions of them at most, every one of them
// for @everyone from an admin or the owner, and replyAuthor, the author of the message it replies to: never me, the
// author. None in a private conversation, where every message counts as one.
func (s *Service) mentioned(ctx context.Context, me domain.Member, body, replyAuthor string) ([]string, error) {
	if me.CommunityID == "" {
		return nil, nil
	}
	names, all := map[string]bool{}, false
	for _, n := range Mentions(body) {
		switch n = strings.ToLower(n); {
		case n == "everyone": // a name for all, never one person's
			all = true
		case len(names) < MaxMentions:
			names[n] = true
		}
	}
	if len(names) == 0 && !all && replyAuthor == "" {
		return nil, nil
	}
	everyone := all && domain.Can(me, domain.MentionEveryone)
	members, err := s.communities.Members(ctx, me.UserID, me.CommunityID)
	if err != nil {
		return nil, err
	}
	// shortcut: names and mentions are compared as written, not normalized (golang.org/x/text isn't a dependency); the
	// app sends bodies composed (NFC), so a name stored decomposed isn't matched. Normalize both if that shows up.
	var out []string
	named := 0
	for _, m := range members {
		switch {
		case m.UserID == me.UserID:
		case everyone || m.UserID == replyAuthor:
			out = append(out, m.UserID)
		case names[strings.ToLower(Handle(m.Name))] && named < MaxMentions:
			named++
			out = append(out, m.UserID)
		}
	}
	return out, nil
}

// Handle is how a mention names a person: their name without the characters a mention can't hold (anything but
// letters, digits, "_", "." and "-"), trailing dots dropped. "Ana K." is @AnaK; any case does.
func Handle(name string) string {
	h := strings.Map(func(r rune) rune {
		if word(r) || r == '_' || r == '.' || r == '-' {
			return r
		}
		return -1
	}, name)
	return strings.TrimRight(h, ".")
}

// Typing is the channel I'm typing in, for its members to see: an error when I may not write there.
func (s *Service) Typing(ctx context.Context, me, channelID string) (domain.Channel, error) {
	c, member, err := s.channel(ctx, me, channelID)
	if err == nil {
		err = s.mayWrite(ctx, member, channelID)
	}
	return c, err
}
