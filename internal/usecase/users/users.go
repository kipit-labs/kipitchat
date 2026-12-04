// Package users holds what kipitchat adds to the accounts module's accounts: the profile a person edits.
package users

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

var ErrInvalidLanguage = domain.Coded(domain.ErrInvalid, "invalid_language", "language must be en or fr")

// Service edits the signed-in user's profile.
type Service struct {
	users domain.UserRepository
}

func NewService(users domain.UserRepository) *Service {
	return &Service{users: users}
}

// Profile is a change to the signed-in user's own profile; nil fields stay.
type Profile struct {
	Name     *string `json:"name"`
	Language *string `json:"language"`
}

func (s *Service) UpdateMe(ctx context.Context, me domain.User, p Profile) (domain.User, error) {
	if p.Name != nil {
		me.Name = strings.TrimSpace(*p.Name)
		if utf8.RuneCountInString(me.Name) > accounts.MaxName {
			return domain.User{}, accounts.ErrNameTooLong
		}
	}
	if p.Language != nil {
		if l := *p.Language; l != "" && l != "en" && l != "fr" {
			return domain.User{}, ErrInvalidLanguage
		}
		me.Language = *p.Language
	}
	return me, s.users.UpdateProfile(ctx, me)
}
