package domain

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// ErrFileTooBig comes with the limit, max_mb.
	ErrFileTooBig = Coded(ErrInvalid, "file_too_big", "the file is larger than this server takes")
	ErrFilesOff   = Coded(ErrInvalid, "files_off", "this server takes no files but pictures")
	// ErrDiskFull refuses a picture or a file that would leave the database no room to write.
	ErrDiskFull = Coded(ErrUnavailable, "disk_full", "the server's disk is full")
)

// File is a message's file other than a picture, kept as it was sent under the message's id. Its name is cleaned
// (FileName); what it holds is never looked at nor told, only downloaded.
type File struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// maxFileName is the longest file name kept, in bytes: with room for what a file system adds to it (255 at most).
const maxFileName = 200

// FileName is name made safe to save under on any system: its last part, without the characters a system refuses, those
// that hide or reorder it (a right-to-left override shows "exe.pdf" for "fdp.exe") and dots at its ends. A long one is
// cut before its extension; one with nothing left is "file".
func FileName(name string) string {
	name = strings.ToValidUTF8(name, "")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case r == '\u200c' || r == '\u200d': // joiners: Persian words and emoji are written with them
			return r
		case unicode.IsControl(r), unicode.In(r, unicode.Cf):
			return -1
		case strings.ContainsRune(`<>:"|?*`, r):
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	if len(name) > maxFileName {
		ext := filepath.Ext(name)
		if len(ext) > 20 {
			ext = ""
		}
		cut := maxFileName - len(ext)
		for !utf8.RuneStart(name[cut]) {
			cut--
		}
		name = name[:cut] + ext
	}
	if name == "" {
		return "file"
	}
	return name
}
