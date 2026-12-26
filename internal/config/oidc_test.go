package config_test

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gamevault/internal/config"
)

func TestLoad_singleSignOn(t *testing.T) {
	complete := map[string]string{
		"GAMEVAULT_OIDC_ISSUER":         "https://id.example.com",
		"GAMEVAULT_OIDC_CLIENT_ID":      "gamevault",
		"GAMEVAULT_OIDC_REDIRECT_URL":   "https://games.example.com/auth/oidc/callback",
		"GAMEVAULT_OIDC_ALLOWED_GROUPS": "games, family",
	}

	for name, tc := range map[string]struct {
		change map[string]string
		err    string
	}{
		"complete":                {nil, ""},
		"no client id":            {map[string]string{"GAMEVAULT_OIDC_CLIENT_ID": ""}, "GAMEVAULT_OIDC_CLIENT_ID"},
		"another callback path":   {map[string]string{"GAMEVAULT_OIDC_REDIRECT_URL": "https://games.example.com/"}, "GAMEVAULT_OIDC_REDIRECT_URL"},
		"a callback with no host": {map[string]string{"GAMEVAULT_OIDC_REDIRECT_URL": "/auth/oidc/callback"}, "GAMEVAULT_OIDC_REDIRECT_URL"},
		"nobody allowed":          {map[string]string{"GAMEVAULT_OIDC_ALLOWED_GROUPS": " , "}, "GAMEVAULT_OIDC_ALLOWED_GROUPS"},
	} {
		t.Run(name, func(t *testing.T) {
			vars := maps.Clone(complete)
			maps.Copy(vars, tc.change)

			for k, v := range vars {
				t.Setenv(k, v)
			}

			c, err := config.Load(nil)
			if tc.err != "" {
				assert.ErrorContains(t, err, tc.err)
				return
			}

			require.NoError(t, err)
			assert.True(t, c.OIDC.Enabled())
			assert.Equal(t, []string{"games", "family"}, c.OIDC.AllowedGroups)
			assert.Equal(t, []string{"openid", "profile", "email"}, c.OIDC.Scopes)
		})
	}

	t.Run("off by default", func(t *testing.T) {
		c, err := config.Load(nil)
		require.NoError(t, err)
		assert.False(t, c.OIDC.Enabled())
	})
}
