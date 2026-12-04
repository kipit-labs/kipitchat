// Package messages holds the rules of a text channel's messages: its community's members read and send them, their
// author edits them, the author or an admin deletes them.
package messages

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/usecase/communities"
	"github.com/kipit-labs/kipitchat/internal/usecase/limit"
)

const (
	// MaxBody is the longest message, in characters.
	MaxBody = 4000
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

// Service runs the messages' rules for the signed-in user, me in every call. A channel of a community I'm not in is
// not found, and so is a message under a channel it isn't in.
type Service struct {
	repo        domain.MessageRepository
	channels    domain.ChannelRepository
	communities *communities.Service
	sends       *limit.Limiter
	allSends    *limit.Limiter
}

func NewService(repo domain.MessageRepository, channels domain.ChannelRepository, c *communities.Service) *Service {
	return &Service{repo: repo, channels: channels, communities: c, sends: limit.New(sends, sendWindow),
		allSends: limit.New(allSends, sendWindow)}
}

// channel is the text channel id and me in its community: not found when I'm not a member, or for a voice channel,
// which has no messages.
func (s *Service) channel(ctx context.Context, me, id string) (domain.Channel, domain.Member, error) {
	c, err := s.channels.Channel(ctx, id)
	if err != nil {
		return c, domain.Member{}, err
	}
	m, err := s.communities.Member(ctx, me, c.CommunityID)
	if err == nil && c.Kind != domain.ChannelText {
		err = domain.ErrNotFound
	}
	return c, m, err
}

// body is b trimmed, if it is a valid message.
func body(b string) (string, error) {
	b = strings.TrimSpace(b)
	if b == "" || utf8.RuneCountInString(b) > MaxBody {
		return "", ErrInvalidBody
	}
	return b, nil
}

// Draft is a message to send. Nonce is the client's key for it: sending again with it, after a network failure,
// gives the message sent rather than a second one.
type Draft struct {
	Nonce   string `json:"nonce"`
	Body    string `json:"body"`
	ReplyTo string `json:"reply_to"`
}

// Send posts d in the channel, replying to a message of the same channel that isn't deleted. created is false when d
// was sent before, with its nonce. Each person sends up to 5 messages per 5 seconds in a channel, 10 in all.
func (s *Service) Send(ctx context.Context, me, channelID string, d Draft) (m domain.Message, created bool, err error) {
	if _, _, err := s.channel(ctx, me, channelID); err != nil {
		return m, false, err
	}
	if d.Body, err = body(d.Body); err != nil {
		return m, false, err
	}
	if d.Nonce == "" || len(d.Nonce) > maxNonce {
		return m, false, domain.ErrInvalid
	}
	if sent, err := s.sent(ctx, me, channelID, d.Nonce); err == nil || !domain.IsKind(err, domain.ErrNotFound) {
		return sent, false, err
	}
	m = domain.Message{ID: ids.New(), ChannelID: channelID, AuthorID: me, Nonce: d.Nonce, Body: d.Body}
	if d.ReplyTo != "" {
		r, err := s.repo.Message(ctx, channelID, d.ReplyTo)
		if err == nil && r.DeletedAt != nil {
			err = domain.ErrNotFound
		}
		if err != nil {
			return domain.Message{}, false, err
		}
		m.ReplyTo = &domain.Reply{ID: r.ID}
	}
	if err := s.allSends.Take(me); err != nil {
		return domain.Message{}, false, err
	}
	if err := s.sends.Take(me + " " + channelID); err != nil {
		return domain.Message{}, false, err
	}
	if err := s.repo.CreateMessage(ctx, m); domain.IsKind(err, domain.ErrConflict) { // sent meanwhile
		sent, err := s.sent(ctx, me, channelID, d.Nonce)
		return sent, false, err
	} else if err != nil {
		return domain.Message{}, false, err
	}
	m, err = s.repo.Message(ctx, channelID, m.ID)
	return m, err == nil, err
}

// sent is the message I sent with nonce, in the channel: ErrConflict when it went to another one.
func (s *Service) sent(ctx context.Context, me, channelID, nonce string) (domain.Message, error) {
	m, err := s.repo.MessageByNonce(ctx, me, nonce)
	if err == nil && m.ChannelID != channelID {
		return domain.Message{}, domain.ErrConflict
	}
	return m, err
}

// message is the message id of the channel, not deleted, and me in its community.
func (s *Service) message(ctx context.Context, me, channelID, id string) (domain.Message, domain.Member, error) {
	_, member, err := s.channel(ctx, me, channelID)
	if err != nil {
		return domain.Message{}, member, err
	}
	m, err := s.repo.Message(ctx, channelID, id)
	if err == nil && m.DeletedAt != nil {
		err = domain.ErrNotFound
	}
	return m, member, err
}

// Edit changes the body of a message of mine.
func (s *Service) Edit(ctx context.Context, me, channelID, id, b string) (domain.Message, error) {
	m, _, err := s.message(ctx, me, channelID, id)
	if err != nil {
		return m, err
	}
	if m.AuthorID != me {
		return domain.Message{}, communities.ErrNotAllowed
	}
	if b, err = body(b); err != nil {
		return domain.Message{}, err
	}
	if err := s.repo.EditMessage(ctx, channelID, id, me, b); err != nil {
		return domain.Message{}, err
	}
	return s.repo.Message(ctx, channelID, id)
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
	if err := s.repo.DeleteMessage(ctx, channelID, id, me); err != nil {
		return domain.Message{}, err
	}
	m.Body = ""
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
	return s.repo.Messages(ctx, channelID, before, after, PageSize)
}

// Typing is the channel I'm typing in, for its members to see: not found when I may not write there.
func (s *Service) Typing(ctx context.Context, me, channelID string) (domain.Channel, error) {
	c, _, err := s.channel(ctx, me, channelID)
	return c, err
}
