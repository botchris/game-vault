// Package oidc implements the auth service's single sign-on port with an OpenID Connect provider:
// the authorization code flow with PKCE.
package oidc

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	appauth "gamevault/internal/application/auth"
	"gamevault/internal/config"
	"gamevault/internal/domain/auth"
)

// requestTimeout bounds each request to the provider: a person is waiting for the page.
const requestTimeout = 15 * time.Second

// Provider implements appauth.IdentityProvider.
type Provider struct {
	cfg  config.OIDC
	http *http.Client

	mu         sync.Mutex
	discovered *gooidc.Provider
}

var _ appauth.IdentityProvider = (*Provider)(nil)

// New returns the provider of a configuration. It makes no request: the provider is discovered on the
// first sign-in, so Game Vault starts even when the provider is down. The client uses the default
// transport, so the certificate validation setting applies.
func New(cfg config.OIDC) *Provider {
	return &Provider{
		cfg:  cfg,
		http: &http.Client{Timeout: requestTimeout},
	}
}

// discover reads the provider's discovery document once; a failure is tried again next time.
func (p *Provider) discover(ctx context.Context) (*gooidc.Provider, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.discovered != nil {
		return p.discovered, nil
	}

	d, err := gooidc.NewProvider(gooidc.ClientContext(ctx, p.http), p.cfg.Issuer)
	if err != nil {
		return nil, err
	}

	p.discovered = d

	return d, nil
}

func (p *Provider) oauth(d *gooidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     p.cfg.ClientID,
		ClientSecret: p.cfg.ClientSecret,
		Endpoint:     d.Endpoint(),
		RedirectURL:  p.cfg.RedirectURL,
		Scopes:       p.cfg.Scopes,
	}
}

// SignInURL implements appauth.IdentityProvider.
func (p *Provider) SignInURL(ctx context.Context, a appauth.SignInAttempt) (string, error) {
	d, err := p.discover(ctx)
	if err != nil {
		return "", err
	}

	return p.oauth(d).AuthCodeURL(a.State, gooidc.Nonce(a.Nonce), oauth2.S256ChallengeOption(a.Verifier)), nil
}

// Identify implements appauth.IdentityProvider.
func (p *Provider) Identify(ctx context.Context, a appauth.SignInAttempt, code string) (auth.Identity, error) {
	d, err := p.discover(ctx)
	if err != nil {
		return auth.Identity{}, err
	}

	ctx = gooidc.ClientContext(ctx, p.http)

	token, err := p.oauth(d).Exchange(ctx, code, oauth2.VerifierOption(a.Verifier))
	if err != nil {
		return auth.Identity{}, fmt.Errorf("exchanging the code: %w", err)
	}

	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return auth.Identity{}, errors.New("the provider sent no ID token (is the openid scope missing?)")
	}

	// Verify checks the signature, the issuer, the audience and the expiry, but not the nonce.
	idToken, err := d.Verifier(&gooidc.Config{ClientID: p.cfg.ClientID}).Verify(ctx, raw)
	if err != nil {
		return auth.Identity{}, err
	}

	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(a.Nonce)) != 1 {
		return auth.Identity{}, errors.New("the ID token answers another sign-in")
	}

	var claims map[string]any
	if err := idToken.Claims(&claims); err != nil {
		return auth.Identity{}, fmt.Errorf("reading the ID token: %w", err)
	}

	return auth.Identity{
		Subject:           idToken.Subject,
		PreferredUsername: text(claims["preferred_username"]),
		Email:             text(claims["email"]),
		EmailVerified:     claims["email_verified"] == true || claims["email_verified"] == "true", // some providers send a string
		Groups:            texts(claims[p.cfg.GroupsClaim]),
	}, nil
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

// texts reads a claim that is a list of strings, or a single one.
func texts(v any) []string {
	if s := text(v); s != "" {
		return []string{s}
	}

	list, _ := v.([]any)
	out := make([]string, 0, len(list))

	for _, e := range list {
		if s := text(e); s != "" {
			out = append(out, s)
		}
	}

	return out
}
