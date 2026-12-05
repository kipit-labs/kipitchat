package domain

import (
	"errors"
	"slices"

	"github.com/kipit-labs/kipitid/accounts"
)

// kind is a kind of failure the accounts module knows too, each by its own error: the store's errors of it match
// theirs (errors.Is), so its rules need no mapping.
type kind struct {
	msg  string
	same []error
}

func (k *kind) Error() string                 { return k.msg }
func (k *kind) Is(target error) bool          { return slices.Contains(k.same, target) }
func newKind(msg string, same ...error) error { return &kind{msg, same} }

// Kinds of failure; the API answers each with its own HTTP status.
var (
	ErrNotFound     = newKind("not found", accounts.ErrNotFound)
	ErrConflict     = newKind("conflict", accounts.ErrConflict)
	ErrUnauthorized = newKind("unauthorized", accounts.ErrUnauthorized)
	ErrForbidden    = newKind("forbidden", accounts.ErrForbidden)
	ErrInvalid      = newKind("invalid input", accounts.ErrInvalid)
	ErrLimited      = newKind("too many attempts", accounts.ErrLimited)
	// ErrUnavailable is the server too busy for it now: try again shortly.
	ErrUnavailable = newKind("unavailable")
)

// IsKind is errors.Is(err, k) that also takes the accounts module's own errors of kind k, which don't know kipitchat's.
func IsKind(err, k error) bool {
	if errors.Is(err, k) {
		return true
	}
	var kk *kind
	if errors.As(k, &kk) {
		for _, s := range kk.same {
			if errors.Is(err, s) {
				return true
			}
		}
	}
	return false
}

// Error is a failure the user can act on. Code names it for the web app, which shows the message in the user's
// language (errors.<code> in web/src/locales, or the accounts package's for the accounts module's), filled in with
// Params. The accounts module's errors are of it.
type Error = accounts.Error

// Codes lists kipitchat's own Error codes, for the test that each has a translation. The accounts module's are
// translated by its UI package.
var Codes []string

// Coded declares a user-facing error of kind with its code.
func Coded(kind error, code, msg string) *Error {
	Codes = append(Codes, code)
	return &Error{Kind: kind, Code: code, Msg: msg}
}
