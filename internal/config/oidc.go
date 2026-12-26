package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// OIDCCallbackPath is where the single sign-on provider sends the browser back.
const OIDCCallbackPath = "/auth/oidc/callback"

// OIDC configures single sign-on with an OpenID Connect provider. It comes from the environment only:
// a client secret given as a flag would show in the list of processes.
type OIDC struct {
	// Issuer is the provider's address, the one its discovery document hangs from. Empty turns
	// single sign-on off.
	Issuer       string
	ClientID     string
	ClientSecret string

	// RedirectURL is Game Vault's public address followed by OIDCCallbackPath, as registered at the
	// provider. It is never guessed from the request, whose headers the caller controls.
	RedirectURL string

	// Name is what the sign-in button calls the provider.
	Name   string
	Scopes []string

	// GroupsClaim is the claim of the ID token that lists the person's groups.
	GroupsClaim string

	// AllowedUsers and AllowedGroups say who gets in (see auth.AccessRule).
	AllowedUsers  []string
	AllowedGroups []string
}

// Enabled reports whether single sign-on is on.
func (o OIDC) Enabled() bool { return o.Issuer != "" }

func loadOIDC() (OIDC, error) {
	o := OIDC{
		Issuer:        strings.TrimSpace(env("GAMEVAULT_OIDC_ISSUER", "")),
		ClientID:      env("GAMEVAULT_OIDC_CLIENT_ID", ""),
		ClientSecret:  strings.TrimSpace(env("GAMEVAULT_OIDC_CLIENT_SECRET", "")),
		RedirectURL:   env("GAMEVAULT_OIDC_REDIRECT_URL", ""),
		Name:          env("GAMEVAULT_OIDC_NAME", "SSO"),
		Scopes:        strings.Fields(env("GAMEVAULT_OIDC_SCOPES", "openid profile email")),
		GroupsClaim:   env("GAMEVAULT_OIDC_GROUPS_CLAIM", "groups"),
		AllowedUsers:  splitList(env("GAMEVAULT_OIDC_ALLOWED_USERS", "")),
		AllowedGroups: splitList(env("GAMEVAULT_OIDC_ALLOWED_GROUPS", "")),
	}
	if !o.Enabled() {
		return OIDC{}, nil
	}

	return o, o.validate()
}

// validate refuses a half-made configuration at start-up, instead of at the first sign-in. Saying who
// gets in is required: with a public provider, leaving it out would let in anyone with an account.
func (o OIDC) validate() error {
	if o.ClientID == "" {
		return errors.New("GAMEVAULT_OIDC_CLIENT_ID is required with GAMEVAULT_OIDC_ISSUER")
	}

	u, err := url.Parse(o.RedirectURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != OIDCCallbackPath {
		return fmt.Errorf("GAMEVAULT_OIDC_REDIRECT_URL must be Game Vault's address followed by %s, e.g. https://games.example.com%s",
			OIDCCallbackPath, OIDCCallbackPath)
	}

	if o.Name == "" {
		return errors.New("GAMEVAULT_OIDC_NAME must not be empty: it is the text of the sign-in button")
	}

	if len(o.AllowedUsers) == 0 && len(o.AllowedGroups) == 0 {
		return errors.New("say who may sign in with GAMEVAULT_OIDC_ALLOWED_GROUPS or GAMEVAULT_OIDC_ALLOWED_USERS (\"*\" allows everyone the provider signs in)")
	}

	return nil
}
