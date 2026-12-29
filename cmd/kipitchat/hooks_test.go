package main

import (
	"context"
	"slices"
	"testing"
	"time"

	kipitidclient "github.com/kipit-labs/kipitid/client"
)

type fakePeople struct{ kipitidclient.People }

func (fakePeople) UserID(_ context.Context, subject string) (string, error) {
	return "id-" + subject, nil
}
func (fakePeople) UpsertUser(context.Context, kipitidclient.User) error { return nil }
func (fakePeople) RevokeSessions(context.Context, string, string, time.Time) error {
	return nil
}
func (fakePeople) DeleteUser(context.Context, string) error              { return nil }
func (fakePeople) SetCursor(context.Context, kipitidclient.Cursor) error { return nil }

// A page of kipitid's changes rechecks the sockets of the people it banned, signed out or deleted, each once, when the
// cursor moves past it; nobody else's.
func TestWatchedPeople(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	var calls [][]string
	var told []string
	w := watch(fakePeople{}, func(ids []string) { calls = append(calls, ids) }, func(_ context.Context, id string) func() {
		return func() { told = append(told, id) }
	})
	_ = w.UpsertUser(ctx, kipitidclient.User{Subject: "renamed", Name: "R"})
	_ = w.UpsertUser(ctx, kipitidclient.User{Subject: "ana", Banned: true})
	_ = w.RevokeSessions(ctx, "ana", "", time.Now())
	_ = w.DeleteUser(ctx, "bo")
	if len(calls) != 0 {
		t.Fatalf("before the cursor: %v", calls)
	}
	_ = w.SetCursor(ctx, kipitidclient.Cursor{})
	_ = w.SetCursor(ctx, kipitidclient.Cursor{})
	if len(calls) != 1 || !slices.Equal(slices.Sorted(slices.Values(calls[0])), []string{"id-ana", "id-bo"}) {
		t.Errorf("rechecked %v", calls)
	}
	if !slices.Equal(told, []string{"id-bo"}) {
		t.Errorf("told of %v going", told)
	}
}
