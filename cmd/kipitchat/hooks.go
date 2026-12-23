package main

import (
	"context"
	"sync"
	"time"

	kipitidclient "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

// watched is kipitid's people, noting whose sessions a change may end (a ban, a sign-out, a deletion): ended gets
// them once per page of changes, as the cursor moves past it, so a sync rechecks those people's sockets only. A
// deletion is told (gone).
type watched struct {
	kipitidclient.People
	ended func(userIDs []string)
	gone  gone
	mu    sync.Mutex
	dirty map[string]struct{}
}

func watch(p kipitidclient.People, ended func([]string), g gone) *watched {
	return &watched{People: p, ended: ended, gone: g, dirty: map[string]struct{}{}}
}

func (w *watched) note(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.dirty[id] = struct{}{}
}

func (w *watched) noteSubject(ctx context.Context, subject string) {
	if id, err := w.UserID(ctx, subject); err == nil && id != "" {
		w.note(id)
	}
}

func (w *watched) UpsertUser(ctx context.Context, u kipitidclient.User) error {
	err := w.People.UpsertUser(ctx, u)
	if err == nil && u.Banned {
		w.noteSubject(ctx, u.Subject)
	}
	return err
}

func (w *watched) RevokeSessions(ctx context.Context, subject, sid string, before time.Time) error {
	err := w.People.RevokeSessions(ctx, subject, sid, before)
	if err == nil {
		w.noteSubject(ctx, subject)
	}
	return err
}

func (w *watched) DeleteUser(ctx context.Context, subject string) error {
	id, _ := w.UserID(ctx, subject) // gone after
	if id == "" {
		return w.People.DeleteUser(ctx, subject)
	}
	tell := w.gone(ctx, id)
	err := w.People.DeleteUser(ctx, subject)
	if err == nil {
		w.note(id)
		tell()
	}
	return err
}

func (w *watched) SetCursor(ctx context.Context, c kipitidclient.Cursor) error {
	if err := w.People.SetCursor(ctx, c); err != nil {
		return err
	}
	w.mu.Lock()
	ids := make([]string, 0, len(w.dirty))
	for id := range w.dirty {
		ids = append(ids, id)
	}
	clear(w.dirty)
	w.mu.Unlock()
	if len(ids) > 0 {
		w.ended(ids)
	}
	return nil
}

// gone is called before userID's account goes (deleted, or leaving kipitchat); what it returns, once it went: the
// communities they were in are told, and drop their erased messages.
type gone func(ctx context.Context, userID string) (tell func())

// telling is the store as the accounts module sees it, telling of each account that goes (gone).
type telling struct {
	domain.AccountRepository
	gone gone
}

func (r telling) DeleteUser(ctx context.Context, id string) error {
	tell := r.gone(ctx, id)
	err := r.AccountRepository.DeleteUser(ctx, id)
	if err == nil {
		tell()
	}
	return err
}

func (r telling) LeaveUser(ctx context.Context, id string) error {
	tell := r.gone(ctx, id)
	err := r.AccountRepository.LeaveUser(ctx, id)
	if err == nil {
		tell()
	}
	return err
}

// friendships is where friendships and blocks are written, by kipitid's sync or here, telling those it changes something
// for. A block is told to who made it, and to the other only the friendship or request it ended, as unfriending does:
// a frame more would tell them. A request from someone blocked is told to them alone.
type friendships struct {
	social.Repo
	tell func(userIDs ...string)
}

func (f friendships) CreateFriendship(ctx context.Context, fr social.Friendship) error {
	err := f.Repo.CreateFriendship(ctx, fr)
	if err == nil {
		f.tellUnblocking(ctx, fr.RequesterID, fr.AddresseeID)
	}
	return err
}

func (f friendships) AcceptFriendship(ctx context.Context, requesterID, addresseeID string, at time.Time) error {
	err := f.Repo.AcceptFriendship(ctx, requesterID, addresseeID, at)
	if err == nil {
		f.tell(requesterID, addresseeID)
	}
	return err
}

func (f friendships) DeleteFriendship(ctx context.Context, a, b string) error {
	err := f.Repo.DeleteFriendship(ctx, a, b)
	if err == nil {
		f.tellUnblocking(ctx, a, b)
	}
	return err
}

// tellUnblocking tells a and b, but for one who blocked the other.
func (f friendships) tellUnblocking(ctx context.Context, a, b string) {
	ab, ba, err := f.BlocksBetween(ctx, a, b)
	if err != nil {
		return // their pages show it once fetched again
	}
	if !ab {
		f.tell(a)
	}
	if !ba {
		f.tell(b)
	}
}

func (f friendships) CreateBlock(ctx context.Context, b social.Block) error {
	return f.block(ctx, b.BlockerID, b.BlockedID, func() error { return f.Repo.CreateBlock(ctx, b) })
}

func (f friendships) DeleteBlock(ctx context.Context, blockerID, blockedID string) error {
	return f.block(ctx, blockerID, blockedID, func() error { return f.Repo.DeleteBlock(ctx, blockerID, blockedID) })
}

func (f friendships) block(ctx context.Context, blocker, blocked string, write func() error) error {
	_, before := f.GetFriendship(ctx, blocker, blocked)
	if err := write(); err != nil {
		return err
	}
	if _, after := f.GetFriendship(ctx, blocker, blocked); before == nil && after != nil {
		f.tell(blocker, blocked)
	} else {
		f.tell(blocker)
	}
	return nil
}
