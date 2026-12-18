package accounts

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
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

func TestGoogleOwnsOnlyGmailAndWorkspaceAddresses(t *testing.T) {
	for claims, want := range map[string]providerIdentity{
		`{"sub":"1","email":"ash@gmail.com","email_verified":true}`:                       {"1", "ash@gmail.com", true},
		`{"sub":"1","email":"ash@pallet.town","email_verified":true,"hd":"pallet.town"}`:  {"1", "ash@pallet.town", true},
		`{"sub":"1","email":"ash@pallet.town","email_verified":true}`:                     {"1", "ash@pallet.town", false},
		`{"sub":"1","email":"ash@notgmail.com","email_verified":true}`:                    {"1", "ash@notgmail.com", false},
		`{"sub":"1","email":"ash@pallet.town","email_verified":false,"hd":"pallet.town"}`: {"1", "", false},
	} {
		token := "e30." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".c2ln"
		got, err := googleIdentity(t.Context(), Provider{}, tokenResponse{IDToken: token})
		assert.NoError(t, err)
		assert.Equal(t, want, got, claims)
	}
	for _, token := range []string{"", "a.b", "e30.!.c2ln", "e30.bm90IGpzb24.c2ln"} {
		_, err := googleIdentity(t.Context(), Provider{}, tokenResponse{IDToken: token})
		assert.Error(t, err, token)
	}
}

func TestRefusedTokenRequestSaysWhy(t *testing.T) {
	for body, want := range map[string]string{
		`{"error":"invalid_client","error_description":"x"}`: `400 Bad Request: "invalid_client"`,
		`{"error":{"code":400}}`:                             "400 Bad Request",
		"<html>":                                             "400 Bad Request",
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(body))
		}))
		req, _ := http.NewRequest(http.MethodPost, server.URL, nil)
		err := doJSON(req, &tokenResponse{})
		server.Close()
		if assert.Error(t, err) {
			assert.Contains(t, err.Error(), want)
		}
	}
}
