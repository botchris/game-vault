package auth

import (
	"regexp"
	"slices"
	"strings"
)

// Identity is a person as a single sign-on provider describes them, once the provider's answer was
// verified.
type Identity struct {
	// Subject is the provider's own id for the person: unique and never reused.
	Subject string

	// PreferredUsername is the name the person goes by at the provider. It may change and may not be
	// unique, so it only suggests a username and never gives access.
	PreferredUsername string
	Email             string

	// EmailVerified reports that the provider says the address belongs to the person.
	EmailVerified bool
	Groups        []string
}

// anyone in AllowedUsers lets in everyone the provider signs in.
const anyone = "*"

// AccessRule says which people of a single sign-on provider may use Game Vault. A person needs to
// match one entry of either list; an empty rule lets nobody in.
type AccessRule struct {
	// Users are subjects or verified email addresses, or "*" for everyone the provider signs in.
	Users []string

	// Groups are values of the provider's groups claim.
	Groups []string
}

// Empty reports whether the rule lets nobody in.
func (a AccessRule) Empty() bool { return len(a.Users) == 0 && len(a.Groups) == 0 }

// Allows reports whether the person may use Game Vault. An address the provider did not verify is
// ignored: at some providers anybody can claim any address.
func (a AccessRule) Allows(id Identity) bool {
	for _, u := range a.Users {
		if u == anyone || u == id.Subject {
			return true
		}

		if id.EmailVerified && id.Email != "" && strings.EqualFold(u, id.Email) {
			return true
		}
	}

	return slices.ContainsFunc(a.Groups, func(g string) bool { return slices.Contains(id.Groups, g) })
}

// fallbackUsername names the user when the provider gives no usable name.
const fallbackUsername = "owner"

var reNotUsername = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// Username suggests a valid username: the preferred username, or else the email address, without
// its domain.
func (id Identity) Username() string {
	for _, name := range []string{id.PreferredUsername, id.Email} {
		name, _, _ = strings.Cut(name, "@")

		name = strings.Trim(reNotUsername.ReplaceAllString(name, "-"), "-")
		if len(name) > maxUsername {
			name = name[:maxUsername]
		}

		if reUsername.MatchString(name) {
			return name
		}
	}

	return fallbackUsername
}
