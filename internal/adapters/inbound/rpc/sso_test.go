package rpc_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"connectrpc.com/connect"
	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/coreos/go-oidc/v3/oidc/oidctest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"gamevault/internal/config"
	pb "gamevault/internal/gen/gamevault/v1"
	"gamevault/internal/gen/gamevault/v1/gamevaultv1connect"
)

// fakeIdP is an OpenID Connect provider that signs in whoever its claims describe. Like a real one, it
// ties a code to the nonce and the PKCE challenge of the request that asked for it.
type fakeIdP struct {
	url    string
	key    *rsa.PrivateKey
	signer *rsa.PrivateKey // the key tokens are signed with: another than key for a forged one
	claims map[string]any  // on top of the standard ones, which they may replace

	nonce     string
	challenge string
	exchanges int
}

func newFakeIdP(t *testing.T) *fakeIdP {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	idp := &fakeIdP{
		key:    key,
		signer: key,
	}
	discovery := &oidctest.Server{PublicKeys: []oidctest.PublicKey{{
		PublicKey: key.Public(),
		KeyID:     "k1",
		Algorithm: gooidc.RS256,
	}}}

	mux := http.NewServeMux()
	mux.Handle("/", discovery)
	mux.HandleFunc("POST /token", idp.token)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	discovery.SetIssuer(srv.URL)

	idp.url = srv.URL

	return idp
}

func (f *fakeIdP) token(w http.ResponseWriter, r *http.Request) {
	f.exchanges++

	if r.FormValue("code") != "good-code" || oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != f.challenge {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}

	claims := map[string]any{
		"iss":   f.url,
		"aud":   "gamevault",
		"sub":   "abc-123",
		"exp":   time.Now().Add(time.Hour).Unix(),
		"nonce": f.nonce,
	}
	for k, v := range f.claims {
		claims[k] = v
	}

	raw, _ := json.Marshal(claims)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"access_token": "at",
		"token_type":   "Bearer",
		"id_token":     oidctest.SignIDToken(f.signer, "k1", gooidc.RS256, string(raw)),
	})
}

// ssoBrowser is a browser behind an HTTPS proxy, never on a trusted network. It does not follow
// redirects, so tests see each step.
type ssoBrowser struct {
	*http.Client

	t    *testing.T
	base string
}

func newSSOBrowser(t *testing.T, base string) ssoBrowser {
	hc := clientWith("", map[string]string{"X-Forwarded-For": "203.0.113.9"})
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	return ssoBrowser{
		Client: hc,
		t:      t,
		base:   base,
	}
}

// get returns where a page redirects to.
func (b ssoBrowser) get(path string) *url.URL {
	b.t.Helper()

	req, err := http.NewRequestWithContext(b.t.Context(), http.MethodGet, b.base+path, nil)
	require.NoError(b.t, err)

	res, err := b.Do(req)
	require.NoError(b.t, err)

	defer res.Body.Close()

	require.Equal(b.t, http.StatusFound, res.StatusCode)

	to, err := res.Location()
	require.NoError(b.t, err)

	return to
}

// start leaves for the provider and returns the state it must send back.
func (b ssoBrowser) start(idp *fakeIdP) string {
	b.t.Helper()

	q := b.get("/auth/oidc/login").Query()
	idp.nonce, idp.challenge = q.Get("nonce"), q.Get("code_challenge")

	return q.Get("state")
}

func (b ssoBrowser) finish(state string) string {
	b.t.Helper()
	return b.get("/auth/oidc/callback?code=good-code&state=" + url.QueryEscape(state)).RequestURI()
}

func (b ssoBrowser) status(ctx context.Context) *pb.GetAuthStatusResponse {
	b.t.Helper()

	st, err := gamevaultv1connect.NewAuthServiceClient(b.Client, b.base).GetAuthStatus(ctx, connect.NewRequest(&pb.GetAuthStatusRequest{}))
	require.NoError(b.t, err)

	return st.Msg
}

func ssoConfig(idp *fakeIdP) config.OIDC {
	return config.OIDC{
		Issuer:        idp.url,
		ClientID:      "gamevault",
		ClientSecret:  "secret",
		RedirectURL:   "https://games.example.com/auth/oidc/callback",
		Name:          "Example ID",
		Scopes:        []string{"openid", "profile"},
		GroupsClaim:   "groups",
		AllowedGroups: []string{"games"},
	}
}

func TestSingleSignOn(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	idp := newFakeIdP(t)
	idp.claims = map[string]any{
		"preferred_username": "ada@example.com",
		"groups":             []string{"games"},
	}
	c := newServerWithOIDC(t, ssoConfig(idp), &fakeProvider{})
	b := newSSOBrowser(t, c.baseURL)

	t.Run("GIVEN a server with no user, WHEN an allowed person signs in", func(t *testing.T) {
		st := b.status(ctx)
		require.Nil(t, st.Principal)
		require.Equal(t, "Example ID", st.SsoName)

		require.Equal(t, "/", b.finish(b.start(idp)))

		t.Run("THEN the user is created and has a session", func(t *testing.T) {
			p := b.status(ctx).Principal
			assert.Equal(t, "session", p.GetMethod())
			assert.Equal(t, "ada", p.GetName())
		})
	})

	t.Run("GIVEN that user has no password", func(t *testing.T) {
		auth := gamevaultv1connect.NewAuthServiceClient(b.Client, c.baseURL)

		t.Run("THEN no password signs in, not even an empty one", func(t *testing.T) {
			for _, password := range []string{"", "anything at all"} {
				_, err := auth.Login(ctx, connect.NewRequest(&pb.LoginRequest{
					Username: "ada",
					Password: password,
				}))
				assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
			}
		})

		t.Run("WHEN it sets one THEN the current password is asked from then on", func(t *testing.T) {
			settings, err := auth.GetAuthSettings(ctx, connect.NewRequest(&pb.GetAuthSettingsRequest{}))
			require.NoError(t, err)
			require.True(t, settings.Msg.HasUser)
			require.False(t, settings.Msg.HasPassword)

			change := &pb.ChangePasswordRequest{NewPassword: "correct horse"}
			_, err = auth.ChangePassword(ctx, connect.NewRequest(change))
			require.NoError(t, err)

			require.Equal(t, "/", b.finish(b.start(idp))) // changing it closed the session

			_, err = auth.ChangePassword(ctx, connect.NewRequest(change))
			assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
		})
	})
}

func TestSingleSignOn_refused(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	idp := newFakeIdP(t)
	c := newServerWithOIDC(t, ssoConfig(idp), &fakeProvider{})
	forger, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	allowed := []string{"games"}

	for name, tc := range map[string]struct {
		claims map[string]any
		signer *rsa.PrivateKey
		want   string
	}{
		"an account in no allowed group": {map[string]any{"groups": []string{"other"}}, idp.key, "not_allowed"},
		"an account without groups":      {nil, idp.key, "not_allowed"},
		"a forged token":                 {map[string]any{"groups": allowed}, forger, "failed"},
		"another nonce":                  {map[string]any{"groups": allowed, "nonce": "replayed"}, idp.key, "failed"},
		"a token for another client":     {map[string]any{"groups": allowed, "aud": "another"}, idp.key, "failed"},
		"an expired token":               {map[string]any{"groups": allowed, "exp": 1}, idp.key, "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			idp.claims, idp.signer = tc.claims, tc.signer
			b := newSSOBrowser(t, c.baseURL)

			assert.Equal(t, "/?sso_error="+tc.want, b.finish(b.start(idp)))
			assert.Nil(t, b.status(ctx).Principal)
		})
	}

	// From here on the provider would let the person in: what is refused is the way back.
	idp.claims, idp.signer = map[string]any{"groups": allowed}, idp.key

	t.Run("an answer to a sign-in this browser did not start", func(t *testing.T) {
		state := newSSOBrowser(t, c.baseURL).start(idp)
		asked := idp.exchanges

		assert.Equal(t, "/?sso_error=failed", newSSOBrowser(t, c.baseURL).finish(state), "no cookie")

		b := newSSOBrowser(t, c.baseURL)
		b.start(idp)
		assert.Equal(t, "/?sso_error=failed", b.finish(state), "the state of another browser")
		assert.Equal(t, asked, idp.exchanges, "the provider must not be asked")
	})

	t.Run("an answer used twice", func(t *testing.T) {
		b := newSSOBrowser(t, c.baseURL)
		state := b.start(idp)

		require.Equal(t, "/", b.finish(state))
		assert.Equal(t, "/?sso_error=failed", b.finish(state))
	})

	t.Run("the person cancels at the provider", func(t *testing.T) {
		b := newSSOBrowser(t, c.baseURL)
		to := b.get("/auth/oidc/callback?error=access_denied&state=" + url.QueryEscape(b.start(idp)))
		assert.Equal(t, "/?sso_error=failed", to.RequestURI())
	})
}

func TestSingleSignOn_providerDown(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()

	cfg := ssoConfig(&fakeIdP{url: down.URL})
	b := newSSOBrowser(t, newServerWithOIDC(t, cfg, &fakeProvider{}).baseURL)

	assert.Equal(t, "/?sso_error=unavailable", b.get("/auth/oidc/login").RequestURI())
}

func TestSingleSignOn_off(t *testing.T) {
	c := newServer(t, &fakeProvider{})

	for _, path := range []string{"/auth/oidc/login", "/auth/oidc/callback?state=x&code=y"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, c.baseURL+path, nil)
		require.NoError(t, err)

		req.AddCookie(&http.Cookie{
			Name:  "gv_sso",
			Value: "x.y.z",
		})

		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		res.Body.Close()

		assert.Equal(t, http.StatusNotFound, res.StatusCode, path)
	}
}
