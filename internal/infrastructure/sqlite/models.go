package sqlite

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// The tables as bun models; each converts to and from its domain entity.

type userRow struct {
	bun.BaseModel `bun:"table:users,alias:u"`

	ID              string `bun:"id,pk"`
	Email           string `bun:"email,nullzero"` // NULL for a person a provider's sync makes, who never signed in
	EmailVerifiedAt *time.Time
	Name            string
	Username        string `bun:",nullzero"`
	PasswordHash    string
	Language        string
	BannedAt        *time.Time
	BanReason       string
	CreatedAt       time.Time
	TOTPSecret      string `bun:"totp_secret"`
	LinkOwed        bool   `bun:"link_owed"`
	// SessionsRevokedAt and KipitidBanned are kipitid's, for the sign-ins it made before them.
	SessionsRevokedAt *time.Time
	KipitidBanned     bool
	Picture           string
	AvatarID          string     `bun:"avatar_id"`
	MFA               bool       `bun:"mfa,scanonly"`
	LastSignInAt      *time.Time `bun:"last_sign_in_at,scanonly"`
	Groups            []groupRow `bun:"rel:has-many,join:id=user_id"`
}

type groupRow struct {
	bun.BaseModel `bun:"table:user_groups,alias:g"`

	UserID string `bun:"user_id,pk"`
	Name   string `bun:"name,pk"`
}

func newUserRow(u domain.User) userRow {
	return userRow{ID: u.ID, Email: u.Email, EmailVerifiedAt: tsp(u.EmailVerifiedAt), Name: u.Name, Username: u.Username,
		PasswordHash: u.PasswordHash, Language: u.Language, BannedAt: tsp(u.BannedAt), BanReason: u.BanReason, CreatedAt: u.CreatedAt,
		TOTPSecret: u.TOTPSecret, LinkOwed: u.LinkOwed, SessionsRevokedAt: tsp(u.SessionsRevokedAt), KipitidBanned: u.KipitidBanned, Picture: u.Picture, AvatarID: u.AvatarID}
}

// domain lists groups as an empty list rather than nil, for the JSON.
func (r userRow) domain() domain.User {
	groups := make([]string, len(r.Groups))
	for i, g := range r.Groups {
		groups[i] = g.Name
	}
	return domain.User{Account: accounts.Account{ID: r.ID, Email: r.Email, EmailVerifiedAt: r.EmailVerifiedAt, Name: r.Name,
		Username: r.Username, PasswordHash: r.PasswordHash, Groups: groups, Language: r.Language, BannedAt: r.BannedAt,
		BanReason: r.BanReason, CreatedAt: r.CreatedAt, TOTPSecret: r.TOTPSecret, MFA: r.MFA, LastSignInAt: r.LastSignInAt,
		LinkOwed: r.LinkOwed}, SessionsRevokedAt: r.SessionsRevokedAt, KipitidBanned: r.KipitidBanned, Picture: r.Picture, AvatarID: r.AvatarID}
}

type sessionRow struct {
	bun.BaseModel `bun:"table:sessions,alias:session"`

	ID         string `bun:"id,pk"`
	TokenHash  string
	UserID     string
	UserAgent  string
	IP         string `bun:"ip"`
	CreatedAt  time.Time
	LastUsedAt time.Time
	ExpiresAt  time.Time
	// AMR is space-separated.
	AMR         string `bun:"amr"`
	MFAAt       *time.Time
	ConfirmedAt *time.Time
	IDToken     string `bun:"id_token"`
	SID         string `bun:"sid"`
	Admin       bool
}

func (r sessionRow) domain() accounts.Session {
	return accounts.Session{ID: r.ID, TokenHash: r.TokenHash, UserID: r.UserID, UserAgent: r.UserAgent, IP: r.IP,
		CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt, ExpiresAt: r.ExpiresAt, AMR: strings.Fields(r.AMR), MFAAt: r.MFAAt,
		ConfirmedAt: r.ConfirmedAt, IDToken: r.IDToken, SID: r.SID, Admin: r.Admin}
}

type inviteRow struct {
	bun.BaseModel `bun:"table:invites,alias:invite"`

	ID        string `bun:"id,pk"`
	TokenHash string
	Email     string
	CreatedBy string
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
	Emailed   bool
	OpenedAt  *time.Time
}

func (r inviteRow) domain() accounts.Invite {
	return accounts.Invite{ID: r.ID, TokenHash: r.TokenHash, Email: r.Email, CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, UsedAt: r.UsedAt, Emailed: r.Emailed}
}

type resetRow struct {
	bun.BaseModel `bun:"table:password_resets,alias:reset"`

	TokenHash string `bun:"token_hash,pk"`
	UserID    string
	CreatedAt time.Time
	ExpiresAt time.Time
	Recovery  bool
}

func (r resetRow) domain() accounts.PasswordReset {
	return accounts.PasswordReset{TokenHash: r.TokenHash, UserID: r.UserID, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, Recovery: r.Recovery}
}

type auditRow struct {
	bun.BaseModel `bun:"table:audit_events,alias:audit"`

	ID        string `bun:"id,pk"`
	At        time.Time
	Kind      accounts.AuditKind
	Email     string
	Actor     string
	IP        string `bun:"ip"`
	Net       string
	UserAgent string
	Detail    string
}

func (r auditRow) domain() accounts.AuditEvent {
	return accounts.AuditEvent{ID: r.ID, At: r.At, Kind: r.Kind, Email: r.Email, Actor: r.Actor, IP: r.IP,
		UserAgent: r.UserAgent, Detail: r.Detail}
}

type passkeyRow struct {
	bun.BaseModel `bun:"table:passkeys,alias:passkey"`

	ID           string `bun:"id,pk"`
	UserID       string
	Name         string
	CredentialID string
	Credential   string
	Synced       bool
	CreatedAt    time.Time
	LastUsedAt   *time.Time
}

func (r passkeyRow) domain() accounts.Passkey {
	return accounts.Passkey{ID: r.ID, UserID: r.UserID, Name: r.Name, CredentialID: r.CredentialID,
		Credential: []byte(r.Credential), Synced: r.Synced, CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt}
}

type recoveryRow struct {
	bun.BaseModel `bun:"table:recovery_codes,alias:recovery"`

	UserID   string `bun:"user_id,pk"`
	CodeHash string `bun:"code_hash,pk"`
}

type identityRow struct {
	bun.BaseModel `bun:"table:identities,alias:identity"`

	ID         string `bun:"id,pk"`
	UserID     string
	Issuer     string
	Subject    string
	Email      string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

func (r identityRow) domain() accounts.ExternalIdentity {
	return accounts.ExternalIdentity{ID: r.ID, UserID: r.UserID, Issuer: r.Issuer, Subject: r.Subject, Email: r.Email,
		CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt}
}

type communityRow struct {
	bun.BaseModel `bun:"table:communities,alias:c"`

	ID        string `bun:"id,pk"`
	Name      string
	OwnerID   string
	CreatedAt time.Time
	Role      string `bun:"role,scanonly"` // the asking user's, in a list, and their notify level
	Notify    string `bun:"notify,scanonly"`
}

func (r communityRow) domain() domain.Community {
	return domain.Community{ID: r.ID, Name: r.Name, OwnerID: r.OwnerID, CreatedAt: r.CreatedAt, Role: domain.Role(r.Role),
		Notify: domain.NotifyLevel(r.Notify)}
}

type memberRow struct {
	bun.BaseModel `bun:"table:members,alias:m"`

	CommunityID string `bun:"community_id,pk"`
	UserID      string `bun:"user_id,pk"`
	Role        string
	JoinedAt    time.Time
	// Notify is what the community pushes them; written alone (SetCommunityNotify), its default when they join.
	Notify   string `bun:"notify,scanonly"`
	Name     string `bun:"name,scanonly"`
	Picture  string `bun:"picture,scanonly"`
	AvatarID string `bun:"avatar_id,scanonly"`
	// Added is ChannelMembers' alone.
	Added bool `bun:"added,scanonly"`
}

func (r memberRow) domain() domain.Member {
	return domain.Member{CommunityID: r.CommunityID, UserID: r.UserID, Name: r.Name, Picture: r.Picture, AvatarID: r.AvatarID, Role: domain.Role(r.Role), JoinedAt: r.JoinedAt,
		Notify: domain.NotifyLevel(r.Notify), Added: r.Added}
}

type banRow struct {
	bun.BaseModel `bun:"table:bans,alias:b"`

	CommunityID string `bun:"community_id,pk"`
	UserID      string `bun:"user_id,pk"`
	BannedBy    string `bun:"banned_by,nullzero"`
	Reason      string
	CreatedAt   time.Time
	Name        string `bun:"name,scanonly"`
	Picture     string `bun:"picture,scanonly"`
	AvatarID    string `bun:"avatar_id,scanonly"`
}

func (r banRow) domain() domain.Ban {
	return domain.Ban{CommunityID: r.CommunityID, UserID: r.UserID, Name: r.Name, Picture: r.Picture, AvatarID: r.AvatarID, By: r.BannedBy, Reason: r.Reason, CreatedAt: r.CreatedAt}
}

type communityInviteRow struct {
	bun.BaseModel `bun:"table:community_invites,alias:ci"`

	Code        string `bun:"code,pk"`
	CommunityID string
	CreatedBy   string
	MaxUses     int
	Uses        int
	ExpiresAt   *time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time
}

func (r communityInviteRow) domain() domain.CommunityInvite {
	return domain.CommunityInvite{Code: r.Code, CommunityID: r.CommunityID, CreatedBy: r.CreatedBy, MaxUses: r.MaxUses, Uses: r.Uses,
		ExpiresAt: r.ExpiresAt, RevokedAt: r.RevokedAt, CreatedAt: r.CreatedAt}
}

type channelRow struct {
	bun.BaseModel `bun:"table:channels,alias:ch"`

	ID          string `bun:"id,pk"`
	CommunityID string `bun:"community_id,nullzero"` // NULL for a private conversation
	Kind        string
	Name        string
	Position    int
	Private     bool
	CreatedAt   time.Time
}

func (r channelRow) domain() domain.Channel {
	return domain.Channel{ID: r.ID, CommunityID: r.CommunityID, Kind: domain.ChannelKind(r.Kind), Name: r.Name, Position: r.Position,
		Private: r.Private}
}

type messageRow struct {
	bun.BaseModel `bun:"table:messages,alias:msg"`

	ID         string `bun:"id,pk"`
	ChannelID  string
	AuthorID   string `bun:"author_id,nullzero"` // NULL once the author's account is deleted
	Nonce      string
	Body       string
	ReplyTo    string `bun:"reply_to,nullzero"`
	GIF        string `bun:"gif,nullzero"`     // JSON, domain.GIF
	Picture    string `bun:"picture,nullzero"` // JSON, domain.Picture
	File       string `bun:"file,nullzero"`    // JSON, domain.File
	MissedCall bool
	CreatedAt  time.Time
	EditedAt   *time.Time
	DeletedAt  *time.Time
	Seq        int64 `bun:"seq,scanonly"` // set by a trigger: its place in the search index
	// From the channel, the authors and the message replied to.
	CommunityID         string `bun:"community_id,scanonly"`
	AuthorName          string `bun:"author_name,scanonly"`
	AuthorPicture       string `bun:"author_picture,scanonly"`
	AuthorAvatarID      string `bun:"author_avatar_id,scanonly"`
	ReplyAuthorID       string `bun:"reply_author_id,scanonly,nullzero"`
	ReplyAuthorName     string `bun:"reply_author_name,scanonly"`
	ReplyAuthorPicture  string `bun:"reply_author_picture,scanonly"`
	ReplyAuthorAvatarID string `bun:"reply_author_avatar_id,scanonly"`
	ReplyBody           string `bun:"reply_body,scanonly"`
	ReplyDeleted        bool   `bun:"reply_deleted,scanonly"`
	ReplyGIF            bool   `bun:"reply_gif,scanonly"`
	ReplyPicture        bool   `bun:"reply_has_picture,scanonly"`
	ReplyFile           string `bun:"reply_file,scanonly"`
	ReplyMissedCall     bool   `bun:"reply_missed_call,scanonly"`
	Preview             string `bun:"preview,scanonly"`   // JSON, domain.Preview
	Reactions           string `bun:"reactions,scanonly"` // JSON, []domain.Reaction (reactionsOf)
}

func (r messageRow) domain() domain.Message {
	m := domain.Message{ID: r.ID, ChannelID: r.ChannelID, CommunityID: r.CommunityID, AuthorID: r.AuthorID, AuthorName: r.AuthorName,
		AuthorPicture: r.AuthorPicture, AuthorAvatarID: r.AuthorAvatarID, Nonce: r.Nonce, Body: r.Body, MissedCall: r.MissedCall, CreatedAt: r.CreatedAt, EditedAt: r.EditedAt, DeletedAt: r.DeletedAt}
	if r.ReplyTo != "" {
		m.ReplyTo = &domain.Reply{ID: r.ReplyTo, AuthorID: r.ReplyAuthorID, AuthorName: r.ReplyAuthorName, AuthorPicture: r.ReplyAuthorPicture, AuthorAvatarID: r.ReplyAuthorAvatarID, Body: r.ReplyBody,
			Deleted: r.ReplyDeleted, GIF: r.ReplyGIF, Picture: r.ReplyPicture, File: r.ReplyFile, MissedCall: r.ReplyMissedCall}
	}
	if r.GIF != "" {
		var g domain.GIF
		if json.Unmarshal([]byte(r.GIF), &g) == nil { // written by CreateMessage only
			m.GIF = &g
		}
	}
	if r.Picture != "" {
		var p domain.Picture
		if json.Unmarshal([]byte(r.Picture), &p) == nil { // written by CreateMessage only
			m.Picture = &p
		}
	}
	if r.File != "" {
		var f domain.File
		if json.Unmarshal([]byte(r.File), &f) == nil { // written by CreateMessage only
			m.File = &f
		}
	}
	if r.Preview != "" {
		var p domain.Preview
		if json.Unmarshal([]byte(r.Preview), &p) == nil { // written by SavePreview only
			m.Preview = &p
		}
	}
	_ = json.Unmarshal([]byte(r.Reactions), &m.Reactions) // written by reactionsOf only
	return m
}
