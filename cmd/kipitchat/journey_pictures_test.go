package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/config"
	"github.com/kipit-labs/kipitchat/internal/domain"
	"github.com/kipit-labs/kipitchat/internal/ids"
	"github.com/kipit-labs/kipitchat/internal/infrastructure/pictures/s3test"
)

// pngFile is a PNG of w × 3 with a text beside its picture: where it was taken.
func pngFile(t *testing.T, w int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, 3))); err != nil {
		t.Fatal(err)
	}
	return slices.Concat(b.Bytes()[:33], []byte("\x00\x00\x00\x10tEXtGPS\x0048.85N 2.29E\x00\x00\x00\x00"), b.Bytes()[33:])
}

type pictureMessage struct {
	message
	Picture *domain.Picture
}

// sendForm posts a form of parts (name, content, …) to the channel's pictures, as the browser does.
func sendForm(t *testing.T, c *client, channel string, out any, parts ...string) response {
	t.Helper()
	return postForm(t, c, "/api/channels/"+channel+"/pictures", "blob", out, parts...)
}

// postForm posts a form of parts (name, content, …), each a file named filename.
func postForm(t *testing.T, c *client, path, filename string, out any, parts ...string) response {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for i := 0; i < len(parts); i += 2 {
		p, _ := form.CreateFormFile(parts[i], filename)
		_, _ = io.WriteString(p, parts[i+1])
	}
	_ = form.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, c.base+path, &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatal(err)
		}
	}
	return response{status: res.StatusCode, body: raw, header: res.Header}
}

func draft(nonce, body string) string {
	b, _ := json.Marshal(map[string]string{"nonce": nonce, "body": body})
	return string(b)
}

func showPicture(t *testing.T, c *client, channel, body string) pictureMessage {
	t.Helper()
	var m pictureMessage
	want(t, "send a picture", sendForm(t, c, channel, &m, "message", draft(ids.New(), body), "picture", string(pngFile(t, 4))), http.StatusCreated)
	return m
}

// files are the pictures on the disk, once those gone are swept.
func (a *testApp) files(t *testing.T) (names []string) {
	t.Helper()
	if err := a.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	es, err := os.ReadDir(a.dataDir + "/pictures")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}

// A member sends a picture with a text or none; the members see it, and no one else, without what its file said beside
// it. Sent again it is the same message; deleted, it can't be fetched any more, and its file goes.
func TestJourneyMessagePictures(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	form := []string{"message", draft("n1", ""), "picture", string(pngFile(t, 4))}
	var m, again pictureMessage
	want(t, "send", sendForm(t, p.member, gen, &m, form...), http.StatusCreated)
	if m.Picture == nil || *m.Picture != (domain.Picture{Type: "image/png", Width: 4, Height: 3}) || m.Body != "" {
		t.Fatalf("message %+v %+v", m, m.Picture)
	}
	want(t, "send again", sendForm(t, p.member, gen, &again, form...), http.StatusOK)
	if again.ID != m.ID || len(p.app.files(t)) != 1 {
		t.Errorf("sent again: %+v, files %v", again, p.app.files(t))
	}

	file := "/api/channels/" + gen + "/pictures/" + m.ID
	r := p.owner.do("GET", file, nil, nil)
	want(t, "its file", r, http.StatusOK)
	h := r.header
	if h.Get("Content-Type") != "image/png" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" ||
		h.Get("Cache-Control") != "private, no-cache" || h.Get("ETag") != `"`+m.ID+`"` {
		t.Errorf("headers %v", h)
	}
	if _, err := png.Decode(bytes.NewReader(r.body)); err != nil || bytes.Contains(r.body, []byte("48.85N")) {
		t.Errorf("file %q: %v", r.body, err)
	}
	want(t, "to a stranger", p.outsider.do("GET", file, nil, nil), http.StatusNotFound)
	want(t, "a stranger's", sendForm(t, p.outsider, gen, nil, form...), http.StatusNotFound)
	want(t, "signed out", p.app.client(t).do("GET", file, nil, nil), http.StatusUnauthorized)

	path := "/api/channels/" + gen + "/messages/" + m.ID
	want(t, "a text added", p.member.do("PATCH", path, map[string]string{"body": "look"}, &m), http.StatusOK)
	if m.Body != "look" || m.Picture == nil {
		t.Errorf("edited %+v", m)
	}
	say(t, p.owner, gen, "nice", m.ID)
	var ms []struct {
		pictureMessage
		ReplyTo *struct{ Picture bool } `json:"reply_to"`
	}
	want(t, "history", p.owner.do("GET", "/api/channels/"+gen+"/messages", nil, &ms), http.StatusOK)
	if len(ms) != 2 || ms[0].Picture == nil || ms[1].ReplyTo == nil || !ms[1].ReplyTo.Picture {
		t.Errorf("history %+v", ms)
	}

	want(t, "delete", p.owner.do("DELETE", path, nil, nil), http.StatusNoContent)
	want(t, "its file, deleted", p.owner.do("GET", file, nil, nil), http.StatusNotFound)
	if got := p.app.files(t); len(got) != 0 {
		t.Errorf("files left: %v", got)
	}
}

// What isn't a picture, or isn't a form as the app sends it, is refused with its reason, a large one's too, and leaves
// no message and no file.
func TestJourneyMessagePicturesRefused(t *testing.T) {
	t.Parallel()
	p := newPeople(t)
	gen := general(t, p.owner, p.id)
	pic, svg := string(pngFile(t, 4)), `<svg xmlns="http://www.w3.org/2000/svg"/>`
	for name, c := range map[string]struct {
		parts []string
		code  string
	}{
		"SVG":             {[]string{"message", draft("n", ""), "picture", svg}, "invalid_picture"},
		"5 MB of nothing": {[]string{"message", draft("n", ""), "picture", strings.Repeat("x", 5<<20)}, "invalid_picture"},
		"too big": {[]string{"message", draft("n", ""), "picture", pic[:33] + "\x00\xa0\x00\x00tEXt" + strings.Repeat("x", domain.MaxPictureBytes)},
			"picture_too_big"},
		"too wide":       {[]string{"message", draft("n", ""), "picture", string(pngFile(t, domain.MaxPictureSide+1))}, "picture_too_large"},
		"no picture":     {[]string{"message", draft("n", "")}, "invalid_body"},
		"no message":     {[]string{"picture", pic}, "invalid_body"},
		"not JSON":       {[]string{"message", "{", "picture", pic}, "invalid_body"},
		"another field":  {[]string{"message", `{"nonce":"n","Picture":"x"}`, "picture", pic}, "invalid_body"},
		"the text wrong": {[]string{"message", draft("n", strings.Repeat("x", 4001)), "picture", pic}, "invalid_message"},
		"with a GIF":     {[]string{"message", `{"nonce":"n","gif":"cat-dance"}`, "picture", pic}, "invalid_message"},
	} {
		want(t, name, sendForm(t, p.member, gen, nil, c.parts...), http.StatusBadRequest, c.code)
	}
	want(t, "JSON", p.member.do("POST", "/api/channels/"+gen+"/pictures", map[string]string{}, nil), http.StatusBadRequest, "invalid_body")
	if ms := history(t, p.owner, gen, ""); len(ms) != 0 {
		t.Errorf("messages %+v", ms)
	}
	es, _ := os.ReadDir(p.app.dataDir + "/pictures")
	if len(es) != 0 {
		t.Errorf("%d files left", len(es))
	}
}

// Between friends, a picture is the two's alone; it goes with its sender's account, deleted at kipitid.
func TestJourneyDirectPictures(t *testing.T) {
	t.Parallel()
	w := connected(t)
	ana, bo, cy := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo"), w.signIn("sub-cy", "Cy")
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	var d domain.Direct
	want(t, "open", ana.do("PUT", "/api/directs/"+me(t, bo).ID, nil, &d), http.StatusOK)
	m, kept := showPicture(t, ana, d.ChannelID, "for you"), showPicture(t, bo, d.ChannelID, "")
	file := "/api/channels/" + d.ChannelID + "/pictures/" + m.ID
	want(t, "bo sees it", bo.do("GET", file, nil, nil), http.StatusOK)
	want(t, "cy doesn't", cy.do("GET", file, nil, nil), http.StatusNotFound)

	w.k.DeleteUser("sub-ana")
	w.pull()
	want(t, "gone with ana", bo.do("GET", file, nil, nil), http.StatusNotFound)
	if got := w.app.files(t); !slices.Equal(got, []string{kept.ID}) {
		t.Errorf("files %v, want bo's alone", got)
	}
}

// With a bucket, a picture sent goes there, members see it through kipitchat, and it leaves the bucket with its message.
// A bucket that is down fails the send, with no message left; sent again once it is back, it goes through.
func TestJourneyPicturesInS3(t *testing.T) {
	t.Parallel()
	b := s3test.New(t)
	app := newTestAppWith(t, func(c *config.Config) {
		c.S3 = &config.S3{Endpoint: b.URL, Bucket: "pics", AccessKeyID: "id", SecretAccessKey: "secret", Region: "us-east-1"}
	})
	ana := app.setUp(t)
	var c community
	want(t, "create", ana.do("POST", "/api/communities", map[string]string{"name": "Club"}, &c), http.StatusCreated)
	gen := general(t, ana, c.ID)

	b.Down(true)
	form := []string{"message", draft("n1", ""), "picture", string(pngFile(t, 4))}
	want(t, "send to a bucket down", sendForm(t, ana, gen, nil, form...), http.StatusInternalServerError)
	if ms := history(t, ana, gen, ""); len(ms) != 0 {
		t.Errorf("messages %+v", ms)
	}
	b.Down(false)
	var m pictureMessage
	want(t, "send again", sendForm(t, ana, gen, &m, form...), http.StatusCreated)
	if got := b.Keys(); !slices.Equal(got, []string{"pictures/" + m.ID}) || len(app.files(t)) != 0 {
		t.Errorf("bucket %v, on the disk %v", got, app.files(t))
	}
	r := ana.do("GET", "/api/channels/"+gen+"/pictures/"+m.ID, nil, nil)
	want(t, "its file", r, http.StatusOK)
	if _, err := png.Decode(bytes.NewReader(r.body)); err != nil || r.header.Get("Content-Type") != "image/png" {
		t.Errorf("file %q: %v", r.body, err)
	}
	want(t, "delete", ana.do("DELETE", "/api/channels/"+gen+"/messages/"+m.ID, nil, nil), http.StatusNoContent)
	if _ = app.files(t); len(b.Keys()) != 0 {
		t.Errorf("left in the bucket: %v", b.Keys())
	}
}
