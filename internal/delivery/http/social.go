package http

import (
	"context"
	"net/http"
	"strings"

	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialhttp"
)

// mountSocial serves kipitid/social's routes; without friends, only people, their pictures and blocks.
func (a *API) mountSocial(mux *http.ServeMux, s Services) {
	all := http.NewServeMux()
	socialhttp.Mount(all, profiles{s.Social}, socialhttp.Options{
		Picture:     s.Picture,
		WriteError:  func(w http.ResponseWriter, _ *http.Request, err error) { a.fail(w, err) },
		CurrentUser: func(r *http.Request) (string, bool) { return a.me(r), true }, // none of them is public here
	})
	for _, route := range socialhttp.Routes {
		if s.FriendsOn || !strings.HasSuffix(route, "/connections") && !strings.Contains(route, "/friends/") {
			mux.Handle(route, all)
		}
	}
}

// profiles answers everyone's profile as private: kipitchat's people have no posts, and an answer that differed for
// someone who blocked the viewer would tell them.
type profiles struct{ socialhttp.Service }

func (p profiles) Profile(ctx context.Context, viewerID, id string) (social.Profile, error) {
	out, err := p.Service.Profile(ctx, viewerID, id)
	out.Visibility, out.CanView = social.VisibilityPrivate, out.Relation == social.RelationSelf
	return out, err
}
