package sqlite

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestPrunePreMigrate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	for _, v := range []int{2, 9, 10, 11, 12} {
		if err := os.WriteFile(fmt.Sprintf("%s.pre-migrate-%d", path, v), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	prunePreMigrate(path)
	left, _ := filepath.Glob(path + ".pre-migrate-*")
	slices.Sort(left)
	want := []string{path + ".pre-migrate-10", path + ".pre-migrate-11", path + ".pre-migrate-12"}
	if !slices.Equal(left, want) {
		t.Errorf("left %v, want %v", left, want)
	}
}

// An upgrade snapshots the database first; an older binary then refuses it, naming the snapshot to restore.
func TestMigrateSnapshotsAndRefusesNewer(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "k.db")
	released := fstest.MapFS{}
	entries, _ := fs.ReadDir(migrations, "migrations")
	for _, e := range entries {
		b, _ := fs.ReadFile(migrations, "migrations/"+e.Name())
		released[e.Name()] = &fstest.MapFile{Data: b}
	}
	db, err := openDB(ctx, path, released)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	next := fstest.MapFS{"99999_next.sql": {Data: []byte("-- +goose Up\nCREATE TABLE later (id TEXT PRIMARY KEY) STRICT;\n")}}
	for k, v := range released {
		next[k] = v
	}
	if db, err = openDB(ctx, path, next); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	snap := fmt.Sprintf("%s.pre-migrate-%d", path, len(entries))
	if _, err := os.Stat(snap); err != nil {
		t.Fatalf("no snapshot before migrating: %v", err)
	}
	if _, err := openDB(ctx, path, released); err == nil || !strings.Contains(err.Error(), "restore "+snap) {
		t.Fatalf("an older binary on a newer database: %v", err)
	}
}
