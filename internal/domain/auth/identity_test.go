package auth_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"gamevault/internal/domain/auth"
)

func TestAccessRule(t *testing.T) {
	person := auth.Identity{
		Subject:           "abc-123",
		PreferredUsername: "ada",
		Email:             "Ada@example.com",
		EmailVerified:     true,
		Groups:            []string{"games"},
	}
	unverified := person
	unverified.EmailVerified = false

	for name, tc := range map[string]struct {
		rule auth.AccessRule
		id   auth.Identity
		want bool
	}{
		"an empty rule":                      {auth.AccessRule{}, person, false},
		"everyone":                           {auth.AccessRule{Users: []string{"*"}}, person, true},
		"the subject":                        {auth.AccessRule{Users: []string{"abc-123"}}, person, true},
		"a verified address, in any case":    {auth.AccessRule{Users: []string{"ada@EXAMPLE.com"}}, person, true},
		"an address the provider only heard": {auth.AccessRule{Users: []string{"ada@example.com"}}, unverified, false},
		"the preferred username":             {auth.AccessRule{Users: []string{"ada"}}, person, false},
		"a group":                            {auth.AccessRule{Groups: []string{"other", "games"}}, person, true},
		"a group in another case":            {auth.AccessRule{Groups: []string{"Games"}}, person, false},
		"a star among the groups":            {auth.AccessRule{Groups: []string{"*"}}, person, false},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.rule.Allows(tc.id))
		})
	}
}

func TestIdentityUsername(t *testing.T) {
	for name, tc := range map[string]struct {
		id   auth.Identity
		want string
	}{
		"a plain name":         {auth.Identity{PreferredUsername: "ada"}, "ada"},
		"a name with a domain": {auth.Identity{PreferredUsername: "ada.l@example.com"}, "ada.l"},
		"spaces and accents":   {auth.Identity{PreferredUsername: "Ada Lovelacé"}, "Ada-Lovelac"},
		"only an address":      {auth.Identity{Email: "ada@example.com"}, "ada"},
		"too short":            {auth.Identity{PreferredUsername: "al"}, "owner"},
		"too long":             {auth.Identity{PreferredUsername: "abcdefghijklmnopqrstuvwxyz0123456789"}, "abcdefghijklmnopqrstuvwxyz012345"},
		"nothing":              {auth.Identity{}, "owner"},
	} {
		t.Run(name, func(t *testing.T) { assert.Equal(t, tc.want, tc.id.Username()) })
	}
}
