package linkpreview

import (
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

func TestParse(t *testing.T) {
	long := strings.Repeat("é", maxTitle+5)
	for name, c := range map[string]struct {
		html, charset string
		want          domain.Page
	}{
		"Open Graph first": {html: `<head><title>Tab</title><meta property="og:title" content="Tomatoes &amp; co"><meta name="description" content="plain">
			<meta property="og:description" content=" All
			about	them "><meta property="og:image" content="/a.png"><meta property="og:image" content="/b.png"></head>`,
			want: domain.Page{Title: "Tomatoes & co", Text: "All about them", Picture: "/a.png"}},
		"a title alone":               {html: "<!doctype html><title>Just &lt;this&gt;</title>", want: domain.Page{Title: "Just <this>"}},
		"names in capitals":           {html: `<META NAME="Twitter:Title" CONTENT="x"><meta name=description content=y>`, want: domain.Page{Title: "x", Text: "y"}},
		"an empty og:title":           {html: `<meta property="og:title" content=" "><title>tab</title>`, want: domain.Page{Title: "tab"}},
		"in a script":                 {html: `<script>"<meta property='og:title' content='no'>"</script><title>yes</title>`, want: domain.Page{Title: "yes"}},
		"in a comment":                {html: `<!-- <title>no</title> --><title>yes</title>`, want: domain.Page{Title: "yes"}},
		"past the head":               {html: `<head></head><body><title>no</title>`},
		"in the body":                 {html: `<body><meta property="og:title" content="no">`},
		"nothing":                     {html: ""},
		"cut short":                   {html: `<title>whole</title><meta name="description" content="ha`, want: domain.Page{Title: "whole"}},
		"too long":                    {html: "<title>" + long + "</title>", want: domain.Page{Title: strings.Repeat("é", maxTitle-1) + "…"}},
		"reversed":                    {html: "<title>\u202egnp.exe\u0007\u2066</title>", want: domain.Page{Title: "gnp.exe"}},
		"Western":                     {html: "<meta charset=ISO-8859-1><title>caf\xe9</title>", want: domain.Page{Title: "café"}},
		"Western, said by the header": {html: "<title>caf\xe9</title>", charset: "windows-1252", want: domain.Page{Title: "café"}},
		"another charset":             {html: "<title>\x83e\x83X\x83g</title>", charset: "shift_jis"},
		"a URL too long":              {html: `<title>x</title><meta property="og:image" content="/` + strings.Repeat("x", maxURL) + `">`, want: domain.Page{Title: "x"}},
	} {
		p, err := parse(strings.NewReader(c.html), c.charset)
		if p != c.want || (err == nil) != (c.want.Title != "") {
			t.Errorf("%s: %+v, %v", name, p, err)
		}
	}
}

// The picture's URL is read from where the page was, and dropped when it isn't a web one.
func TestPage(t *testing.T) {
	picture := ""
	r, base := site(t, func(w http.ResponseWriter, _ *http.Request) {
		page(w, `<title>T</title><meta property="og:image" content="`+picture+`">`)
	})
	for in, want := range map[string]string{
		"../a.png": base + "/a.png", "https://cdn.example/a.png": "https://cdn.example/a.png", "//cdn.example/b": "http://cdn.example/b", "": "",
		"javascript:alert(1)": "", "data:image/png;base64,AA": "", "http://cdn.example:81/a": "", "http://u:p@cdn.example/a": "", "http://[": "",
	} {
		picture = in
		if p, err := r.Page(t.Context(), base+"/x/y"); err != nil || p.Picture != want || p.Site != "127.0.0.1" || p.Title != "T" {
			t.Errorf("%q: %+v, %v", in, p, err)
		}
	}
}
