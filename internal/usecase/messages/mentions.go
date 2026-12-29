package messages

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The mentions of a body, found as the web app's markdown parser finds them (web/src/lib/markdown.ts), which this
// follows step by step: a mention the app shows is one the server counts. Code spans and blocks, escapes, link URLs
// and bare URLs hold none; marks and link texts may. mention-cases.json holds the cases both parsers are tested on.

// maxDepth is how deep marks nest; deeper ones stay text.
const maxDepth = 4

// bidi are the bidi controls the parser drops first.
var bidi = strings.NewReplacer("\u200e", "", "\u200f", "", "\u202a", "", "\u202b", "", "\u202c", "", "\u202d", "",
	"\u202e", "", "\u2066", "", "\u2067", "", "\u2068", "", "\u2069", "")

// Mentions are the names body mentions (@name), "everyone" included, in order, repeats kept.
func Mentions(body string) []string { return find(body).mentions }

// Link is the first web link of body, "" without one.
func Link(body string) string {
	for _, l := range find(body).links {
		if !strings.EqualFold(l[:len("mailto:")], "mailto:") {
			return l
		}
	}
	return ""
}

// found is what a body holds, in order.
type found struct{ mentions, links []string }

func find(body string) (out found) {
	src := bidi.Replace(body)
	at := 0
	for at < len(src) {
		open := index(src, "```", at)
		closing := -1
		if open >= 0 {
			closing = index(src, "```", open+3)
		}
		if closing < 0 {
			break
		}
		inline(src[at:open], 0, true, &out)
		at = closing + 3
	}
	inline(src[at:], 0, true, &out)
	return out
}

// index is the first needle in s at or after from, -1 for none.
func index(s, needle string, from int) int {
	if from > len(s) {
		return -1
	}
	if i := strings.Index(s[from:], needle); i >= 0 {
		return from + i
	}
	return -1
}

// space is JavaScript's \s.
func space(r rune) bool { return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r) }

// word is the parser's [\p{L}\p{N}\p{M}]: marks too, as राम and Zoë written decomposed need them.
func word(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) }

// before is the character before i in s, utf8.RuneError at the start.
func before(s string, i int) rune {
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return r
}

// at is the character at i in s, utf8.RuneError past its end.
func at(s string, i int) rune {
	if i >= len(s) {
		return utf8.RuneError
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return r
}

// inline finds the mentions and links of s as the parser's inline() makes its nodes, at depth; links only where links is true.
func inline(s string, depth int, links bool, out *found) {
	type place struct{ from, at int }
	cache := map[string]place{}
	// find is the first needle at or after from that ok takes; the parser's cache, so each needle reads s once.
	find := func(needle string, from int, ok func(int) bool) int {
		if c, hit := cache[needle]; hit && from >= c.from && (c.at < 0 || c.at >= from) {
			return c.at
		}
		i := index(s, needle, from)
		for i >= 0 && ok != nil && !ok(i) {
			i = index(s, needle, i+1)
		}
		cache[needle] = place{from, i}
		return i
	}
	boundary := func(i int) bool { return i == 0 || space(before(s, i)) || s[i-1] == '(' }
	stop, noURL := -1, 0
	checked := struct {
		end int
		ok  bool
	}{end: -1}
	for i := 0; i < len(s); {
		ch := s[i]
		if ch == '\\' && i+1 < len(s) && strings.IndexByte("*_~`[]@\\", s[i+1]) >= 0 {
			i += 2
			continue
		}
		if ch == '`' {
			if end := find("`", i+1, nil); end > i+1 {
				i = end + 1
				continue
			}
		}
		mark := ""
		switch {
		case strings.HasPrefix(s[i:], "**"), strings.HasPrefix(s[i:], "~~"):
			mark = s[i : i+2]
		case ch == '*' || ch == '_':
			mark = s[i : i+1]
		}
		opens := mark != "_" || i == 0 || !word(before(s, i))
		if next := i + len(mark); mark != "" && opens && depth < maxDepth && next < len(s) && !space(at(s, next)) {
			end := find(mark, next+1, func(e int) bool {
				return !space(before(s, e)) && (mark != "_" || !word(at(s, e+1)))
			})
			if end > 0 {
				inline(s[next:end], depth+1, links, out)
				i = end + len(mark)
				continue
			}
		}
		if mark != "" {
			i += len(mark)
			continue
		}
		if ch == '[' && links && depth < maxDepth {
			mid := find("](", i+1, nil)
			end := -1
			if mid >= 0 {
				end = find(")", mid+2, nil)
			}
			if end >= 0 && checked.end != end {
				checked.end, checked.ok = end, safeHref(s[mid+2:end])
			}
			nl := find("\n", i+1, nil)
			if end >= 0 && checked.ok && mid > i+1 && (nl < 0 || nl > mid) {
				out.links = append(out.links, strings.TrimFunc(s[mid+2:end], space))
				inline(s[i+1:mid], depth+1, false, out)
				i = end + 1
				continue
			}
		}
		if links && i >= noURL && strings.IndexByte("hHmM", ch) >= 0 && boundary(i) && urlScheme(s[i:]) {
			if stop < i {
				for stop = i; stop < len(s) && s[stop] != '<'; {
					r, n := utf8.DecodeRuneInString(s[stop:])
					if space(r) {
						break
					}
					stop += n
				}
			}
			end := stop
			for end > i && strings.IndexByte(".,;:!?)]'\"", s[end-1]) >= 0 {
				end--
			}
			if safeHref(s[i:end]) {
				out.links = append(out.links, s[i:end])
				i = end
				continue
			}
			noURL = stop
		}
		if ch == '@' && boundary(i) {
			n := 1
			for n < len(s)-i {
				r, size := utf8.DecodeRuneInString(s[i+n:])
				if !word(r) && r != '_' && r != '.' && r != '-' {
					break
				}
				n += size
			}
			name := strings.TrimRight(s[i+1:i+n], ".") // a sentence's full stop isn't the name's
			if name != "" {
				out.mentions = append(out.mentions, name)
				i += 1 + len(name)
				continue
			}
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
}

// urlScheme is whether s starts with a scheme bare URLs take.
func urlScheme(s string) bool {
	for _, p := range []string{"http://", "https://", "mailto:"} {
		if len(s) >= len(p) && strings.EqualFold(s[:len(p)], p) {
			return true
		}
	}
	return false
}

// hrefChar is a character of a link's path, query or fragment, or of a mailto address: "%" only as an escape, none of
// \ < > " { } | ^ ` (nor spaces and controls, refused first).
const hrefChar = "(?:[^\\p{Cc}\\\\<>\"{}|^`%]|%[0-9A-Fa-f]{2})"

// href is the URLs links take, the parser's: http or https with a host (letters, digits, marks, "_", "." and "-", or an
// IPv6 address in brackets, no user) and maybe a port, or mailto. One rule, the same regexp on both sides, rather than
// Go's URL parser here and the browser's there, which differ on what they take.
var href = regexp.MustCompile("^(?:[hH][tT][tT][pP][sS]?://(?:[\\p{L}\\p{N}\\p{M}_.-]+|\\[[0-9A-Fa-f:.]+\\])(?::([0-9]{1,5}))?(?:[/?#]" +
	hrefChar + "*)?|[mM][aA][iI][lL][tT][oO]:" + hrefChar + "+)$")

// safeHref is whether raw is a URL links take (href), as the parser's safeHref has it.
func safeHref(raw string) bool {
	s := strings.TrimFunc(raw, space)
	if s == "" || strings.IndexFunc(s, func(r rune) bool { return space(r) || unicode.IsControl(r) }) >= 0 {
		return false
	}
	m := href.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	port, _ := strconv.Atoi(m[1])
	return port <= 65535
}
