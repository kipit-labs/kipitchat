package main

import (
	"net/http"
	"net/url"
	"testing"
)

func search(t *testing.T, c *client, room, q, before string) (out []message) {
	t.Helper()
	v := url.Values{"in": {room}, "q": {q}, "before": {before}}
	want(t, "search "+q, c.do("GET", "/api/search?"+v.Encode(), nil, &out), http.StatusOK)
	return out
}

// Members search the community's messages, newest first, whatever the case and accents: an edited message by its new
// words, a deleted one by none. The others are told there is no such community, and so is who was put out of it.
func TestJourneySearch(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	first := say(t, p.owner, gen, "Les prunes sont mûres", "")
	second := say(t, p.member, gen, "des PRUNES ?", "")
	if ms := search(t, p.member, p.id, "prune", ""); len(ms) != 2 || ms[0].ID != second.ID || ms[1].ID != first.ID || ms[1].AuthorName == "" || ms[1].ChannelID != gen {
		t.Fatalf("found %+v", ms)
	}
	if ms := search(t, p.member, p.id, "prune", second.ID); len(ms) != 1 || ms[0].ID != first.ID {
		t.Errorf("older %+v", ms)
	}
	at := "/api/channels/" + gen + "/messages/"
	want(t, "edit", p.member.do("PATCH", at+second.ID, map[string]string{"body": "des poires ?"}, nil), http.StatusOK)
	want(t, "delete", p.owner.do("DELETE", at+first.ID, nil, nil), http.StatusNoContent)
	if ms := search(t, p.member, p.id, "prunes", ""); len(ms) != 0 {
		t.Errorf("still found %+v", ms)
	}
	if ms := search(t, p.member, p.id, "poires", ""); len(ms) != 1 {
		t.Errorf("edited, found %+v", ms)
	}
	in := "/api/search?q=poires&in="
	want(t, "no word", p.member.do("GET", "/api/search?q=%22&in="+p.id, nil, nil), http.StatusBadRequest, "invalid_search")
	want(t, "nowhere", p.member.do("GET", in, nil, nil), http.StatusNotFound)
	want(t, "a stranger", p.outsider.do("GET", in+p.id, nil, nil), http.StatusNotFound)
	want(t, "kick", p.owner.do("DELETE", "/api/communities/"+p.id+"/members/"+userID(t, p.member), nil, nil), http.StatusNoContent)
	want(t, "kicked", p.member.do("GET", in+p.id, nil, nil), http.StatusNotFound)
}
