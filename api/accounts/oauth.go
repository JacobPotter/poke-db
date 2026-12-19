package accounts

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// --- Config: sign-in providers ---

const (
	// ProviderGoogle and ProviderGitHub name the sign-in providers in URLs,
	// identities and API responses.
	ProviderGoogle = "google"
	ProviderGitHub = "github"

	oauthTimeout     = 10 * time.Second
	maxOAuthResponse = 1 << 20
)

var (
	// ErrUnknownProvider means the provider doesn't exist or isn't configured.
	ErrUnknownProvider = errors.New("accounts: unknown sign-in provider")
	// ErrUnverifiedEmail means the provider has no verified address for the
	// person, so nothing proves which account is theirs.
	ErrUnverifiedEmail = errors.New("accounts: provider has no verified email address")
	// ErrAccountExists means an account has the provider login's address, but
	// the provider can't tell whether the person still owns that address.
	ErrAccountExists = errors.New("accounts: address already has an account")
)

// Provider is an OAuth 2.0 sign-in provider. Build one with GoogleProvider or
// GitHubProvider; tests point its URLs at a local server.
type Provider struct {
	Name         string
	ClientID     string
	ClientSecret string
	// AuthURL is where the browser signs in, TokenURL swaps the code for an
	// access token, and APIURL is the base of the identity endpoints, if the
	// token response doesn't already say who signed in.
	AuthURL  string
	TokenURL string
	APIURL   string

	scope    string
	identity func(ctx context.Context, p Provider, token tokenResponse) (providerIdentity, error)
}

// GoogleProvider returns Google sign-in (OpenID Connect).
func GoogleProvider(clientID, clientSecret string) Provider {
	return Provider{
		Name: ProviderGoogle, ClientID: clientID, ClientSecret: clientSecret,
		AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL: "https://oauth2.googleapis.com/token",
		scope:    "openid email",
		identity: googleIdentity,
	}
}

// GitHubProvider returns GitHub sign-in (an OAuth app).
func GitHubProvider(clientID, clientSecret string) Provider {
	return Provider{
		Name: ProviderGitHub, ClientID: clientID, ClientSecret: clientSecret,
		AuthURL:  "https://github.com/login/oauth/authorize",
		TokenURL: "https://github.com/login/oauth/access_token",
		APIURL:   "https://api.github.com",
		scope:    "user:email",
		identity: githubIdentity,
	}
}

// ProvidersFromEnv returns the providers whose client ID and secret are both
// set: OAUTH_GOOGLE_CLIENT_ID and _SECRET, OAUTH_GITHUB_CLIENT_ID and _SECRET.
func ProvidersFromEnv(getenv func(string) string) []Provider {
	var providers []Provider
	for _, p := range []struct {
		prefix string
		build  func(id, secret string) Provider
	}{
		{"OAUTH_GOOGLE_CLIENT_", GoogleProvider},
		{"OAUTH_GITHUB_CLIENT_", GitHubProvider},
	} {
		id, secret := strings.TrimSpace(getenv(p.prefix+"ID")), strings.TrimSpace(getenv(p.prefix+"SECRET"))
		if id != "" && secret != "" {
			providers = append(providers, p.build(id, secret))
		}
	}
	return providers
}

// --- Logic: the authorization code flow with PKCE ---

// OAuthFlow is one sign-in attempt. The browser keeps it in a cookie while it
// visits the provider, which ties the callback to the browser that started.
type OAuthFlow struct {
	Provider string
	State    string
	Verifier string
	// Link is set when a signed-in account is linking the provider, rather
	// than signing in with it.
	Link bool
}

// Providers returns the names of the configured sign-in providers.
func (s *Service) Providers() []string {
	names := make([]string, 0, len(s.providers))
	for _, p := range s.providers {
		names = append(names, p.Name)
	}
	return names
}

func (s *Service) provider(name string) (Provider, error) {
	for _, p := range s.providers {
		if p.Name == name {
			return p, nil
		}
	}
	return Provider{}, ErrUnknownProvider
}

// StartOAuth begins a sign-in and returns the provider URL to send the
// browser to.
func (s *Service) StartOAuth(name string) (OAuthFlow, string, error) {
	p, err := s.provider(name)
	if err != nil {
		return OAuthFlow{}, "", err
	}
	state, err := newToken()
	if err != nil {
		return OAuthFlow{}, "", err
	}
	verifier, err := newToken()
	if err != nil {
		return OAuthFlow{}, "", err
	}
	u, err := url.Parse(p.AuthURL)
	if err != nil {
		return OAuthFlow{}, "", fmt.Errorf("accounts: %s auth URL: %w", name, err)
	}
	challenge := sha256.Sum256([]byte(verifier))
	u.RawQuery = url.Values{
		"client_id":             {p.ClientID},
		"redirect_uri":          {s.callbackURL(name)},
		"response_type":         {"code"},
		"scope":                 {p.scope},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"prompt":                {"select_account"},
	}.Encode()
	return OAuthFlow{Provider: name, State: state, Verifier: verifier}, u.String(), nil
}

// callbackURL is the redirect URI registered with the provider.
func (s *Service) callbackURL(name string) string {
	return s.baseURL.String() + "/api/v1/account/oauth/" + name + "/callback"
}

// fetchIdentity swaps the callback's code for the person's identity. The
// access token is used once and not stored.
func (s *Service) fetchIdentity(ctx context.Context, p Provider, code, verifier string) (providerIdentity, error) {
	ctx, cancel := context.WithTimeout(ctx, oauthTimeout)
	defer cancel()
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {p.ClientID},
		"client_secret": {p.ClientSecret},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {s.callbackURL(p.Name)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return providerIdentity{}, fmt.Errorf("accounts: %s token request: %w", p.Name, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token tokenResponse
	if err := doJSON(req, &token); err != nil {
		return providerIdentity{}, fmt.Errorf("accounts: %s token: %w", p.Name, err)
	}
	if token.Error != "" || token.AccessToken == "" {
		return providerIdentity{}, fmt.Errorf("accounts: %s refused the code: %q", p.Name, token.Error)
	}
	identity, err := p.identity(ctx, p, token)
	if err != nil {
		return providerIdentity{}, fmt.Errorf("accounts: %s identity: %w", p.Name, err)
	}
	if identity.subject == "" {
		return providerIdentity{}, fmt.Errorf("accounts: %s identity has no ID", p.Name)
	}
	return identity, nil
}

// --- Transport: provider identity endpoints ---

// providerIdentity is who a provider says signed in. subject is the
// provider's permanent ID for the person. email is empty unless the provider
// has verified it. That may have been long ago: ownsEmail is set only if the
// provider vouches that the address is still the person's.
type providerIdentity struct {
	subject   string
	email     string
	ownsEmail bool
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	// IDToken is who signed in, from OpenID Connect providers (Google).
	IDToken string `json:"id_token"`
	// GitHub reports a bad code with status 200 and this field.
	Error string `json:"error"`
}

// googleIdentity reads the ID token. Its signature needs no check, because it
// came straight from Google over HTTPS.
func googleIdentity(_ context.Context, _ Provider, token tokenResponse) (providerIdentity, error) {
	var claims struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		// HostedDomain is set for Google Workspace accounts.
		HostedDomain string `json:"hd"`
	}
	parts := strings.Split(token.IDToken, ".")
	if len(parts) != 3 {
		return providerIdentity{}, errors.New("no ID token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return providerIdentity{}, fmt.Errorf("decode ID token: %w", err)
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return providerIdentity{}, fmt.Errorf("decode ID token: %w", err)
	}
	identity := providerIdentity{subject: claims.Sub}
	if claims.EmailVerified {
		identity.email = claims.Email
		// Google hands out these addresses itself. It checked any other one
		// when the Google account was made, and it may have a new owner since.
		identity.ownsEmail = claims.HostedDomain != "" ||
			strings.HasSuffix(strings.ToLower(claims.Email), "@gmail.com")
	}
	return identity, nil
}

// githubIdentity never sets ownsEmail: GitHub checks an address once, when it
// is added.
func githubIdentity(ctx context.Context, p Provider, token tokenResponse) (providerIdentity, error) {
	var user struct {
		ID int64 `json:"id"`
	}
	if err := getJSON(ctx, p.APIURL+"/user", token.AccessToken, &user); err != nil {
		return providerIdentity{}, err
	}
	if user.ID == 0 {
		return providerIdentity{}, nil
	}
	// The profile's own email field can be empty, so ask for the list, which
	// also says which addresses are verified.
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := getJSON(ctx, p.APIURL+"/user/emails", token.AccessToken, &emails); err != nil {
		return providerIdentity{}, err
	}
	identity := providerIdentity{subject: strconv.FormatInt(user.ID, 10)}
	for _, e := range emails {
		if e.Primary && e.Verified {
			identity.email = e.Email
		}
	}
	return identity, nil
}

func getJSON(ctx context.Context, endpoint, accessToken string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	return doJSON(req, target)
}

func doJSON(req *http.Request, target any) error {
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		// Token endpoints say why, e.g. invalid_client or redirect_uri_mismatch.
		var reason struct {
			Error string `json:"error"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, maxOAuthResponse)).Decode(&reason) == nil && reason.Error != "" {
			return fmt.Errorf("%s answered %s: %.100q", req.URL.Host, resp.Status, reason.Error)
		}
		return fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxOAuthResponse)).Decode(target); err != nil {
		return fmt.Errorf("decode response from %s: %w", req.URL.Host, err)
	}
	return nil
}
