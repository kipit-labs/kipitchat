package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/pictures/s3test"
)

type fileMessage struct {
	message
	File *domain.File
}

func sendFile(t *testing.T, c *client, channel, name, content, body string, out any) response {
	t.Helper()
	return postForm(t, c, "/api/channels/"+channel+"/files", name, out, "message", draft(ids.New(), body), "file", content)
}

// A member sends a page as a file; the members save it, never open it: whatever it is, it comes as an attachment of no
// type, under a clean name. Strangers don't reach it, and it goes with its message.
func TestJourneyFiles(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	page := "<script>alert(document.cookie)</script>"
	var m fileMessage
	want(t, "send", sendFile(t, p.member, gen, `Été "plan".html`, page, "", &m), http.StatusCreated)
	if m.File == nil || *m.File != (domain.File{Name: "Été _plan_.html", Size: int64(len(page))}) || m.Body != "" {
		t.Fatalf("message %+v %+v", m, m.File)
	}
	file := "/api/channels/" + gen + "/files/" + m.ID
	r := p.owner.do("GET", file, nil, nil)
	want(t, "its file", r, http.StatusOK)
	h := r.header
	if h.Get("Content-Type") != "application/octet-stream" || h.Get("X-Content-Type-Options") != "nosniff" ||
		h.Get("Content-Disposition") != "attachment; filename*=utf-8''%C3%89t%C3%A9%20_plan_.html" ||
		h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" || h.Get("Cache-Control") != "private, no-store" {
		t.Errorf("headers %v", h)
	}
	if string(r.body) != page {
		t.Errorf("file %q", r.body)
	}
	want(t, "to a stranger", p.outsider.do("GET", file, nil, nil), http.StatusNotFound)
	want(t, "a stranger's", sendFile(t, p.outsider, gen, "x", "x", "", nil), http.StatusNotFound)
	want(t, "signed out", p.app.client(t).do("GET", file, nil, nil), http.StatusUnauthorized)
	want(t, "as a picture", p.owner.do("GET", "/api/channels/"+gen+"/pictures/"+m.ID, nil, nil), http.StatusNotFound)
	pic := showPicture(t, p.member, gen, "")
	want(t, "a picture as a file", p.owner.do("GET", "/api/channels/"+gen+"/files/"+pic.ID, nil, nil), http.StatusNotFound)

	say(t, p.owner, gen, "thanks", m.ID)
	var ms []struct {
		fileMessage
		ReplyTo *struct{ File string } `json:"reply_to"`
	}
	want(t, "history", p.owner.do("GET", "/api/channels/"+gen+"/messages", nil, &ms), http.StatusOK)
	if len(ms) != 3 || ms[0].File == nil || ms[2].ReplyTo == nil || ms[2].ReplyTo.File != "Été _plan_.html" {
		t.Errorf("history %+v", ms)
	}
	want(t, "delete", p.owner.do("DELETE", "/api/channels/"+gen+"/messages/"+m.ID, nil, nil), http.StatusNoContent)
	want(t, "its file, deleted", p.owner.do("GET", file, nil, nil), http.StatusNotFound)
	if got := p.app.files(t); !slices.Equal(got, []string{pic.ID}) {
		t.Errorf("files %v, want the picture alone", got)
	}
}

// A file too big, or sent another way than the app does, is refused with its reason and leaves nothing. The app is told
// the limit; with files off, none is taken.
func TestJourneyFilesRefused(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	r := sendFile(t, p.member, gen, "big.zip", strings.Repeat("x", 1<<20+1), "", nil)
	want(t, "too big", r, http.StatusBadRequest, "file_too_big")
	if !strings.Contains(string(r.body), `"max_mb":1`) {
		t.Errorf("no limit in %s", r.body)
	}
	want(t, "far too big", sendFile(t, p.member, gen, "big.zip", strings.Repeat("x", 3<<20), "", nil), http.StatusBadRequest, "file_too_big")
	path := "/api/channels/" + gen + "/files"
	want(t, "no file", postForm(t, p.member, path, "a", nil, "message", draft("n", "hi")), http.StatusBadRequest, "invalid_body")
	want(t, "as a picture", postForm(t, p.member, path, "a", nil, "message", draft("n", "hi"), "picture", "x"), http.StatusBadRequest, "invalid_body")
	want(t, "its name in the JSON", postForm(t, p.member, path, "a", nil, "message", `{"nonce":"n","FileName":"x"}`, "file", "x"), http.StatusBadRequest, "invalid_body")
	if ms := history(t, p.owner, gen, ""); len(ms) != 0 || len(p.app.files(t)) != 0 {
		t.Errorf("messages %+v, files %v", ms, p.app.files(t))
	}

	var state struct {
		MaxFile int64 `json:"max_file"`
	}
	want(t, "state", p.member.do("GET", "/api/auth/state", nil, &state), http.StatusOK)
	if state.MaxFile != 1<<20 {
		t.Errorf("the app is told %d", state.MaxFile)
	}
	off := newTestAppWith(t, func(c *config.Config) { c.MaxFile = 0 })
	ana := off.setUp(t)
	var c community
	want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &c), http.StatusCreated)
	want(t, "files off", sendFile(t, ana, general(t, ana, c.ID), "a", "x", "", nil), http.StatusBadRequest, "files_off")
}

// With a bucket, files go there and leave it, as pictures do.
func TestJourneyFilesInS3(t *testing.T) {
	t.Parallel()
	b := s3test.New(t)
	app := newTestAppWith(t, func(c *config.Config) {
		c.S3 = &config.S3{Endpoint: b.URL, Bucket: "pics", AccessKeyID: "id", SecretAccessKey: "secret", Region: "us-east-1"}
	})
	ana := app.setUp(t)
	var c community
	want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &c), http.StatusCreated)
	gen := general(t, ana, c.ID)
	var m fileMessage
	want(t, "send", sendFile(t, ana, gen, "plan.pdf", "%PDF", "", &m), http.StatusCreated)
	if got := b.Keys(); !slices.Equal(got, []string{"pictures/" + m.ID}) || len(app.files(t)) != 0 {
		t.Errorf("bucket %v, on the disk %v", got, app.files(t))
	}
	if r := ana.do("GET", "/api/channels/"+gen+"/files/"+m.ID, nil, nil); string(r.body) != "%PDF" {
		t.Errorf("file %q", r.body)
	}
	want(t, "delete", ana.do("DELETE", "/api/channels/"+gen+"/messages/"+m.ID, nil, nil), http.StatusNoContent)
	if _ = app.files(t); len(b.Keys()) != 0 {
		t.Errorf("left in the bucket: %v", b.Keys())
	}
}
