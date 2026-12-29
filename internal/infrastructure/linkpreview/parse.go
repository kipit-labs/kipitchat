package linkpreview

import (
	"errors"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// maxTitle and maxText are how much of a page's title and text are kept, in characters.
	maxTitle = 150
	maxText  = 300
	// maxURL is the longest picture URL taken, in bytes.
	maxURL = 2048
)

var errNoTitle = errors.New("linkpreview: a page without a title")

// names are the meta names a title, a text and a picture are read from, the best first. Open Graph's are properties,
// and often written as names.
var names = struct{ title, text, picture []string }{
	title:   []string{"og:title", "twitter:title"},
	text:    []string{"og:description", "twitter:description", "description"},
	picture: []string{"og:image:secure_url", "og:image:url", "og:image", "twitter:image", "twitter:image:src"},
}

// parse reads the head of an HTML page: tags one by one, no tree built, nothing run. charset is what its header says.
func parse(r io.Reader, charset string) (domain.Page, error) {
	z := html.NewTokenizer(r)
	z.SetMaxBuf(maxPage)
	meta, title := map[string]string{}, ""
	for done := false; !done; {
		switch z.Next() {
		case html.ErrorToken: // the page's end, or where it is cut: what was read counts
			done = true
		case html.EndTagToken:
			name, _ := z.TagName()
			done = atom.Lookup(name) == atom.Head
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			switch t.DataAtom {
			case atom.Body:
				done = true
			case atom.Title:
				if title == "" && z.Next() == html.TextToken {
					title = z.Token().Data
				}
			case atom.Meta:
				key, content := "", ""
				for _, a := range t.Attr {
					switch a.Key {
					case "property", "name":
						key = strings.ToLower(strings.TrimSpace(a.Val))
					case "content":
						content = a.Val
					case "charset":
						charset = a.Val
					}
				}
				if _, known := meta[key]; key != "" && !known && len(meta) < 200 { // the first counts, as an article's own picture
					meta[key] = content
				}
			}
		}
	}
	first := func(keys []string) string {
		for _, k := range keys {
			if v := strings.TrimSpace(meta[k]); v != "" {
				return v
			}
		}
		return ""
	}
	p := domain.Page{Title: words(first(names.title), charset, maxTitle), Text: words(first(names.text), charset, maxText), Picture: first(names.picture)}
	if p.Title == "" {
		p.Title = words(title, charset, maxTitle)
	}
	if len(p.Picture) > maxURL {
		p.Picture = ""
	}
	if p.Title == "" {
		return p, errNoTitle
	}
	return p, nil
}

// words is s on one line, in UTF-8, without controls nor the marks that reverse text, limit characters at most.
//
// shortcut: of the older charsets, only the Western one is read; a page in another shows no preview. Take
// golang.org/x/net/html/charset if people miss them (its tables add about 1 MB to the binary).
func words(s, charset string, limit int) string {
	if !utf8.ValidString(s) {
		switch strings.ToLower(charset) {
		case "iso-8859-1", "iso-8859-15", "windows-1252", "latin1":
			var b strings.Builder
			for i := range len(s) {
				b.WriteRune(rune(s[i]))
			}
			s = b.String()
		default:
			return ""
		}
	}
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r), r == utf8.RuneError:
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > limit {
		s = strings.TrimSpace(string([]rune(s)[:limit-1])) + "…"
	}
	return s
}
