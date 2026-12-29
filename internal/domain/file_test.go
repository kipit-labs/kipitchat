package domain

import (
	"strings"
	"testing"
)

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{
		"report.pdf":                         "report.pdf",
		"Été à Nîmes 🍅.zip":                  "Été à Nîmes 🍅.zip",
		"می\u200cروم 👨\u200d👧.txt":           "می\u200cروم 👨\u200d👧.txt",
		"../../etc/passwd":                   "passwd",
		`C:\Users\ana\plan.docx`:             "plan.docx",
		"/":                                  "file",
		"":                                   "file",
		" .. ":                               "file",
		".htaccess":                          "htaccess",
		"a\r\nSet-Cookie: x=1":               "a  Set-Cookie_ x=1",
		"in\u202efdp.exe":                    "infdp.exe",
		"nul\x00l\u200b.txt":                 "null.txt",
		`a"b<c>d|e?f*.txt`:                   "a_b_c_d_e_f_.txt",
		"bad\xff.txt":                        "bad.txt",
		strings.Repeat("é", 150) + ".tar.gz": strings.Repeat("é", 98) + ".gz",
		"x." + strings.Repeat("y", 300):      "x." + strings.Repeat("y", 198),
	} {
		if got := FileName(in); got != want {
			t.Errorf("FileName(%q) = %q, want %q", in, got, want)
		}
	}
}
