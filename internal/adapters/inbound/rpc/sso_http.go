package rpc

import (
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	appauth "gamevault/internal/application/auth"
	"gamevault/internal/domain/auth"
)

const (
	// ssoLoginPath starts a single sign-on. It is a page the browser navigates to, not an RPC: the
	// flow leaves for the provider and comes back.
	ssoLoginPath = "/auth/oidc/login"

	// ssoCookie holds the sign-in under way, only for the two single sign-on paths.
	ssoCookie     = "gv_sso"
	ssoCookiePath = "/auth/oidc/"
	ssoCookieTTL  = 10 * time.Minute
)

// Values of the sso_error parameter the sign-in page explains.
const (
	ssoUnavailable = "unavailable"
	ssoNotAllowed  = "not_allowed"
	ssoFailed      = "failed"
)

// ssoCookieFor builds the cookie of a sign-in under way; an empty value clears it. SameSite=Lax lets
// it come back with the provider's redirect, which is a top-level navigation from another site.
func ssoCookieFor(value string, secure bool) *http.Cookie {
	c := &http.Cookie{
		Name:     ssoCookie,
		Value:    value,
		Path:     ssoCookiePath,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(ssoCookieTTL / time.Second),
	}
	if value == "" {
		c.MaxAge = -1
	}

	return c
}

// ssoAttempt reads the sign-in under way from its cookie.
func ssoAttempt(r *http.Request) (appauth.SignInAttempt, bool) {
	c, err := r.Cookie(ssoCookie)
	if err != nil {
		return appauth.SignInAttempt{}, false
	}

	parts := strings.Split(c.Value, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return appauth.SignInAttempt{}, false
	}

	return appauth.SignInAttempt{
		State:    parts[0],
		Nonce:    parts[1],
		Verifier: parts[2],
	}, true
}

// ssoError sends the browser back to the sign-in page, which explains the reason.
func ssoError(w http.ResponseWriter, r *http.Request, reason string) {
	http.Redirect(w, r, "/?sso_error="+url.QueryEscape(reason), http.StatusFound)
}

// ssoLoginHandler sends the browser to the single sign-on provider.
func ssoLoginHandler(svc *appauth.Service, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		target, a, err := svc.StartSingleSignOn(r.Context())
		if errors.Is(err, auth.ErrSSOOff) {
			http.NotFound(w, r)
			return
		}

		if err != nil {
			log.Error("starting single sign-on", "error", err)
			ssoError(w, r, ssoUnavailable)

			return
		}

		// The three values are base64url, so a dot separates them.
		http.SetCookie(w, ssoCookieFor(a.State+"."+a.Nonce+"."+a.Verifier, authRequest(r).HTTPS))
		http.Redirect(w, r, target, http.StatusFound)
	})
}

// ssoCallbackHandler receives the browser back from the provider and opens the session. Nothing is
// asked to the provider unless this browser started the sign-in the answer belongs to.
func ssoCallbackHandler(svc *appauth.Service, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		req := authRequest(r)
		query := r.URL.Query()

		a, ok := ssoAttempt(r)
		if !ok || subtle.ConstantTimeCompare([]byte(a.State), []byte(query.Get("state"))) != 1 {
			ssoError(w, r, ssoFailed)
			return
		}

		http.SetCookie(w, ssoCookieFor("", req.HTTPS)) // an attempt is used once

		if e := query.Get("error"); e != "" {
			log.Warn("the single sign-on provider refused", "error", e, "description", query.Get("error_description"))
			ssoError(w, r, ssoFailed)

			return
		}

		token, _, err := svc.FinishSingleSignOn(r.Context(), req, a, query.Get("code"))
		switch {
		case err == nil:
			http.SetCookie(w, sessionCookieFor(token, req.HTTPS, appauth.SessionTTL()))
			http.Redirect(w, r, "/", http.StatusFound)
		case errors.Is(err, auth.ErrSSOOff):
			http.NotFound(w, r)
		case errors.Is(err, auth.ErrSSONotAllowed):
			ssoError(w, r, ssoNotAllowed)
		default:
			log.Warn("single sign-on failed", "error", err)
			ssoError(w, r, ssoFailed)
		}
	})
}
