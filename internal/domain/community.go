package domain

import (
	"context"
	"time"
)

// Role is a member's standing in a community: owner, admin or member, from the highest.
type Role string

const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

// rank orders the roles; an unknown one ranks below member.
func (r Role) rank() int {
	switch r {
	case RoleOwner:
		return 3
	case RoleAdmin:
		return 2
	case RoleMember:
		return 1
	}
	return 0
}

// Valid is whether r is one of the three roles.
func (r Role) Valid() bool { return r.rank() > 0 }

// Community is a group of people with its channels. Role is the asking user's in it, where a list or a read for
// someone fills it in.
type Community struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	OwnerID   string    `json:"owner_id"`
	CreatedAt time.Time `json:"created_at"`
	Role      Role      `json:"role,omitempty"`
	// Notify is the asking member's level for it, where Role is filled in.
	Notify NotifyLevel `json:"notify,omitempty"`
}

// Member is a user in a community.
type Member struct {
	CommunityID string    `json:"-"`
	UserID      string    `json:"user_id"`
	Name        string    `json:"name"`
	Picture     string    `json:"picture,omitempty"`
	AvatarID    string    `json:"avatar_id,omitempty"`
	Role        Role      `json:"role"`
	JoinedAt    time.Time `json:"joined_at"`
	// Notify is their own business: no one else sees it.
	Notify NotifyLevel `json:"-"`
	// Added, on the members of a private channel (ChannelMembers), is whether they were added to it: an owner or an admin
	// who was stays in without their role.
	Added bool `json:"added,omitempty"`
}

// Ban keeps a user out of a community: they can't join it again until it is lifted.
type Ban struct {
	CommunityID string    `json:"-"`
	UserID      string    `json:"user_id"`
	Name        string    `json:"name"`
	Picture     string    `json:"picture,omitempty"`
	AvatarID    string    `json:"avatar_id,omitempty"`
	By          string    `json:"by,omitempty"`
	Reason      string    `json:"reason"`
	CreatedAt   time.Time `json:"created_at"`
}

// CommunityInvite is a link to join a community: the code is the credential. MaxUses 0 is no limit, a nil ExpiresAt
// never expires.
type CommunityInvite struct {
	Code        string     `json:"code"`
	CommunityID string     `json:"-"`
	CreatedBy   string     `json:"created_by"`
	MaxUses     int        `json:"max_uses"`
	Uses        int        `json:"uses"`
	ExpiresAt   *time.Time `json:"expires_at"`
	RevokedAt   *time.Time `json:"-"`
	CreatedAt   time.Time  `json:"created_at"`
}

// ChannelKind is text or voice.
type ChannelKind string

const (
	ChannelText  ChannelKind = "text"
	ChannelVoice ChannelKind = "voice"
)

// Channel is a place in a community to write or talk, ordered by Position.
type Channel struct {
	ID          string      `json:"id"`
	CommunityID string      `json:"community_id"`
	Kind        ChannelKind `json:"kind"`
	Name        string      `json:"name"`
	Position    int         `json:"position"`
	// Private is whether only the owner, the admins and the members added to it see it.
	Private bool `json:"private"`
}

// Action is something done in a community that not every member may do.
type Action int

const (
	// EditCommunity renames it.
	EditCommunity Action = iota
	// DeleteCommunity deletes it with everything in it.
	DeleteCommunity
	ManageChannels
	ManageInvites
	// ManageMembers kicks, bans, lifts bans and sets roles: on members the actor outranks (Outranks).
	ManageMembers
	// DeleteMessages deletes anyone's messages; everyone deletes their own.
	DeleteMessages
	// MentionEveryone makes @everyone mention every member; from anyone else it is text.
	MentionEveryone
)

// Can is whether m may do a in their community: the owner anything, admins all but deleting it, members none.
// Someone who isn't a member can't see the community at all: the use cases answer them not found.
func Can(m Member, a Action) bool {
	if a == DeleteCommunity {
		return m.Role == RoleOwner
	}
	return m.Role.rank() >= RoleAdmin.rank()
}

// Outranks is whether actor's role is above target's: only then may actor kick, ban or set the role of target. No
// one outranks the owner.
func Outranks(actor, target Role) bool { return actor.rank() > target.rank() }

// MayGrant is whether actor may give someone role: never one above their own. The owner giving "owner" hands the
// community on.
func MayGrant(actor, role Role) bool { return role.Valid() && role.rank() <= actor.rank() }

// CommunityRepository keeps the communities, their members, bans and invites.
type CommunityRepository interface {
	// CreateCommunity saves c with its owner as a member and its first channel.
	CreateCommunity(ctx context.Context, c Community, first Channel) error
	// Communities are the user's, in the order they joined, with their role in each.
	Communities(ctx context.Context, userID string) ([]Community, error)
	Community(ctx context.Context, id string) (Community, error)
	RenameCommunity(ctx context.Context, id, name string) error
	DeleteCommunity(ctx context.Context, id string) error

	// Member is the user in the community, ErrNotFound when they aren't one.
	Member(ctx context.Context, communityID, userID string) (Member, error)
	Members(ctx context.Context, communityID string) ([]Member, error)
	// RoomIDs are the user ids of the people of a room, for the events only they may get: a community or a channel, by
	// its id.
	RoomIDs(ctx context.Context, room string) ([]string, error)
	CountMembers(ctx context.Context, communityID string) (int, error)
	// RemoveMember has by kick a member they outrank, or, by being them, leave, never the owner: ErrNotFound otherwise.
	RemoveMember(ctx context.Context, communityID, userID, by string) error
	// SetRole has by give a member they outrank admin or member, never above their own role: ErrNotFound otherwise.
	SetRole(ctx context.Context, communityID, userID string, role Role, by string) error
	// SetCommunityNotify sets the member's notify level for the community: ErrNotFound for someone not a member.
	SetCommunityNotify(ctx context.Context, communityID, userID string, level NotifyLevel) error
	// HandOn makes member to the owner, and the owner from an admin, in one go.
	HandOn(ctx context.Context, communityID, from, to string) error

	// BanUser has b.By take b's user, a member they outrank, out of the community and ban them: ErrNotFound otherwise.
	BanUser(ctx context.Context, b Ban) error
	Unban(ctx context.Context, communityID, userID string) error
	Bans(ctx context.Context, communityID string) ([]Ban, error)

	CreateCommunityInvite(ctx context.Context, i CommunityInvite) error
	// CommunityInvite is the invite with code while it lets people in: not revoked, expired nor used up, and its
	// maker still an admin of the community. ErrNotFound otherwise.
	CommunityInvite(ctx context.Context, code string) (CommunityInvite, error)
	// CommunityInvites are the community's invites that still let people in.
	CommunityInvites(ctx context.Context, communityID string) ([]CommunityInvite, error)
	RevokeCommunityInvite(ctx context.Context, communityID, code string) error
	// JoinCommunity makes the user a member through the invite with code and counts the use, if it still lets
	// people in (ErrNotFound) and the user isn't banned (ErrForbidden); ErrConflict for a member already.
	JoinCommunity(ctx context.Context, code, userID string) (Community, error)
}

// ChannelRepository keeps the channels. Reads name who asks: a private channel is not found for those kept out of it.
type ChannelRepository interface {
	// Channels are the community's that me is in, in order, numbered without a gap: one would tell of a private one.
	Channels(ctx context.Context, me, communityID string) ([]Channel, error)
	// Channel is the channel id if me is in it, a private conversation of theirs included: ErrNotFound otherwise.
	Channel(ctx context.Context, me, id string) (Channel, error)
	// ChannelMembers are those of its community who are in the channel, as Members.
	ChannelMembers(ctx context.Context, id string) ([]Member, error)
	// AddToChannel has by let a member of its community in the private channel: ErrNotFound for someone else, or a channel
	// that isn't private. It and the writes below check, as they are made, that by manages the channels still: ErrNotFound
	// otherwise.
	AddToChannel(ctx context.Context, id, userID, by string) error
	// RemoveFromChannel takes them out, with their unreads and notify level there: ErrNotFound when they weren't added.
	RemoveFromChannel(ctx context.Context, id, userID, by string) error
	// CreateChannel adds c after the community's last channel and returns it with its position.
	CreateChannel(ctx context.Context, c Channel, by string) (Channel, error)
	RenameChannel(ctx context.Context, id, name, by string) error
	DeleteChannel(ctx context.Context, id, by string) error
	// OrderChannels puts the community's channels in the order of ids, which holds each of them once (ErrInvalid
	// otherwise).
	OrderChannels(ctx context.Context, communityID string, ids []string, by string) error
}
