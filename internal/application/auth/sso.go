package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"gamevault/internal/domain/auth"
)

// IdentityProvider is the port of a single sign-on provider (OpenID Connect).
type IdentityProvider interface {
	// SignInURL returns the provider's page where the person signs in. The provider sends the
	// browser back with a code and the attempt's state.
	SignInURL(ctx context.Context, a SignInAttempt) (string, error)

	// Identify exchanges the code of an attempt for the person's verified identity.
	Identify(ctx context.Context, a SignInAttempt, code string) (auth.Identity, error)
}

// SignInAttempt holds the secrets that tie a provider's answer to the browser that asked for it. The
// browser keeps them between leaving for the provider and coming back.
type SignInAttempt struct {
	// State comes back with the browser, so an answer nobody here asked for is refused.
	State string

	// Nonce comes back inside the signed identity, so an identity cannot be replayed.
	Nonce string

	// Verifier proves to the provider that the code is exchanged by who asked for it (PKCE).
	Verifier string
}

// WithSingleSignOn lets the people that rule allows sign in through a provider (nobody by default).
// The name is what the sign-in button calls the provider.
func WithSingleSignOn(p IdentityProvider, name string, rule auth.AccessRule) Option {
	return func(s *Service) { s.sso, s.ssoName, s.ssoRule = p, name, rule }
}

// StartSingleSignOn begins a sign-in with the provider: the address to send the browser to, and what
// it must keep until it comes back.
func (s *Service) StartSingleSignOn(ctx context.Context) (string, SignInAttempt, error) {
	if s.sso == nil {
		return "", SignInAttempt{}, auth.ErrSSOOff
	}

	var secrets [3]string

	for i := range secrets {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return "", SignInAttempt{}, err
		}

		secrets[i] = base64.RawURLEncoding.EncodeToString(buf)
	}

	a := SignInAttempt{
		State:    secrets[0],
		Nonce:    secrets[1],
		Verifier: secrets[2],
	}

	url, err := s.sso.SignInURL(ctx, a)
	if err != nil {
		return "", SignInAttempt{}, fmt.Errorf("reaching the single sign-on provider: %w", err)
	}

	return url, a, nil
}

// FinishSingleSignOn opens a session for the person the provider sent back with a code. There is one
// user, so everyone the access rule allows is that user; the first of them creates it when there is
// none.
func (s *Service) FinishSingleSignOn(ctx context.Context, r auth.Request, a SignInAttempt, code string) (string, auth.Principal, error) {
	if s.sso == nil {
		return "", auth.Principal{}, auth.ErrSSOOff
	}

	id, err := s.sso.Identify(ctx, a, code)
	if err != nil {
		return "", auth.Principal{}, fmt.Errorf("%w (%w)", auth.ErrSSOFailed, err)
	}

	if !s.ssoRule.Allows(id) {
		s.log.Warn("single sign-on refused: the account is not allowed", "subject", id.Subject, "client", r.ClientIP.String())
		return "", auth.Principal{}, auth.ErrSSONotAllowed
	}

	u, err := s.repo.FirstUser(ctx)
	if errors.Is(err, auth.ErrNotFound) {
		u = auth.NewUser(id.Username(), "", s.now())
		if err := s.repo.SaveUser(ctx, u); err != nil {
			return "", auth.Principal{}, err
		}

		s.log.Info("user created by single sign-on", "username", u.Username)
	} else if err != nil {
		return "", auth.Principal{}, err
	}

	_ = s.repo.DeleteExpiredSessions(ctx, s.now()) // housekeeping: signing in does not depend on it

	s.log.Info("signed in with single sign-on", "subject", id.Subject)

	return s.newSession(ctx, u, r)
}
