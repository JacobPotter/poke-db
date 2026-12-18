package accounts

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProvidersFromEnv(t *testing.T) {
	env := map[string]string{
		"OAUTH_GOOGLE_CLIENT_ID": "google-id", // no secret, so Google stays off
		"OAUTH_GITHUB_CLIENT_ID": "github-id", "OAUTH_GITHUB_CLIENT_SECRET": "github-secret",
	}
	getenv := func(key string) string { return env[key] }
	providers := ProvidersFromEnv(getenv)
	if assert.Len(t, providers, 1) {
		assert.Equal(t, ProviderGitHub, providers[0].Name)
	}
	env["OAUTH_GOOGLE_CLIENT_SECRET"] = "google-secret"
	assert.Len(t, ProvidersFromEnv(getenv), 2)
}
