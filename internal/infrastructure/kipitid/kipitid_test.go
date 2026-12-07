package kipitid

import (
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/sqlite"
)

// Linking an account takes over the friendships of the person the sync made, changes none at kipitid, and pulls
// kipitid's profile onto it while the link is owed.
func TestSyncAndLink(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "kipitchat.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	k := clienttest.NewKipitid(t, "chat", "secret")
	c := client.New(client.Config{Issuer: k.URL, ClientID: "chat", ClientSecret: "secret", AppURL: "http://chat.test"}, nil)
	puller := c.Puller(st.People(k.URL), st)
	puller.Log = slog.New(slog.DiscardHandler)
	for _, s := range []string{"sub-ana", "sub-bo"} {
		k.SetUser(client.User{Subject: s, Name: s})
	}
	if err := k.Befriend("sub-bo", "sub-ana", true); err != nil {
		t.Fatal(err)
	}
	if err := puller.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	// A snapshot after kipitid's restore has them too.
	k.NewEpoch()
	if err := puller.Sync(ctx); err != nil {
		t.Fatal(err)
	}

	ana, err := st.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@example.com", Name: "Ana", PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.HandOver(ctx, accounts.ExternalIdentity{UserID: ana.ID, Issuer: k.URL, Subject: "sub-ana"}); err != nil {
		t.Fatal(err)
	}
	k.SetUser(client.User{Subject: "sub-ana", Name: "Ana K", Language: "fr"})
	if err := (Kipitid{Puller: puller, Links: st}).Linked(ctx, ana.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.GetUser(ctx, ana.ID); got.Name != "Ana K" || got.Language != "fr" {
		t.Errorf("ana = %+v", got)
	}
	if cs, err := st.ListConnections(ctx, ana.ID); err != nil || len(cs) != 1 || cs[0].Relation != social.RelationFriends {
		t.Errorf("ana's friends = %+v, %v", cs, err)
	}
	if fs := k.Friendships(); len(fs) != 1 {
		t.Errorf("kipitid's friendships = %+v", fs)
	}
}

func TestSynced(t *testing.T) {
	at := time.Now()
	if revoked, banned := (Kipitid{}).Synced(domain.User{SessionsRevokedAt: &at, KipitidBanned: true}); revoked != &at || !banned {
		t.Errorf("synced = %v, %v", revoked, banned)
	}
}
