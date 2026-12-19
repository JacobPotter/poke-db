package controllers_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/JacobPotter/poke-db/api/accounts"
	"github.com/JacobPotter/poke-db/api/controllers"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/routes"
	"github.com/google/uuid"
)

// --- Setup: a fake Google and GitHub ---

// fakeProvider answers the token and identity endpoints of both providers. It
// checks PKCE the way they do.
type fakeProvider struct {
	s        *AccountTestSuite
	subject  string
	githubID int64
	email    string
	verified bool
	// hostedDomain makes the Google login a Workspace account.
	hostedDomain string
	challenge    string
	server       *httptest.Server
}

var nextGitHubID atomic.Int64

// withProviders rebuilds the router with both providers pointed at a fake.
func (s *AccountTestSuite) withProviders() *fakeProvider {
	f := &fakeProvider{
		s: s, subject: uuid.NewString(), githubID: time.Now().UnixNano() + nextGitHubID.Add(1),
		email: s.email, verified: true, hostedDomain: "example.com",
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", f.token)
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		s.Equal("Bearer fake-access-token", r.Header.Get("Authorization"))
		writeJSON(w, map[string]any{"id": f.githubID, "login": "ash", "email": nil})
	})
	mux.HandleFunc("GET /user/emails", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]any{
			{"email": "other-" + f.email, "primary": false, "verified": true},
			{"email": f.email, "primary": true, "verified": f.verified},
		})
	})
	f.server = httptest.NewServer(mux)
	s.T().Cleanup(f.server.Close)

	google := accounts.GoogleProvider("google-id", "google-secret")
	github := accounts.GitHubProvider("github-id", "github-secret")
	for _, p := range []*accounts.Provider{&google, &github} {
		p.AuthURL, p.TokenURL, p.APIURL = f.server.URL+"/authorize", f.server.URL+"/token", f.server.URL
	}
	svc, err := accounts.NewService(models.DB, s.sender, "https://poke.example.com", accounts.WithProviders(google, github))
	s.Require().NoError(err)
	s.svc = svc
	s.router = routes.SetupRouter(models.DB, nil, nil, routes.WithAccounts(svc))
	return f
}

func (f *fakeProvider) token(w http.ResponseWriter, r *http.Request) {
	f.s.NoError(r.ParseForm())
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if r.PostForm.Get("code") != "good-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge {
		writeJSON(w, map[string]string{"error": "bad_verification_code"})
		return
	}
	f.s.Equal("authorization_code", r.PostForm.Get("grant_type"))
	f.s.Contains([]string{"google-secret", "github-secret"}, r.PostForm.Get("client_secret"))
	f.s.Contains(r.PostForm.Get("redirect_uri"), "https://poke.example.com/api/v1/account/oauth/")
	claims, err := json.Marshal(map[string]any{
		"sub": f.subject, "email": f.email, "email_verified": f.verified, "hd": f.hostedDomain,
	})
	f.s.NoError(err)
	writeJSON(w, map[string]string{
		"access_token": "fake-access-token", "token_type": "bearer",
		"id_token": "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".c2ln",
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// --- Helpers: driving the flow like a browser ---

type redirect struct {
	location *url.URL
	cookies  []*http.Cookie
}

func (r redirect) cookie(name string) *http.Cookie {
	for _, c := range r.cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (s *AccountTestSuite) browse(path string, cookies ...*http.Cookie) redirect {
	return s.browseHost("poke.example.com", path, cookies...)
}

func (s *AccountTestSuite) browseHost(host, path string, cookies ...*http.Cookie) redirect {
	req, _ := http.NewRequest(http.MethodGet, path, nil)
	req.Host = host
	for _, c := range cookies {
		if c != nil {
			req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		}
	}
	w := httptest.NewRecorder()
	s.router.ServeHTTP(w, req)
	s.Require().Equal(http.StatusFound, w.Code, w.Body.String())
	location, err := url.Parse(w.Header().Get("Location"))
	s.Require().NoError(err)
	return redirect{location: location, cookies: w.Result().Cookies()}
}

// start opens a provider's start link and returns the attempt cookie and state.
func (s *AccountTestSuite) start(f *fakeProvider, provider string) (*http.Cookie, string) {
	r := s.browse("/api/v1/account/oauth/" + provider + "/start")
	s.Require().Equal("/authorize", r.location.Path)
	q := r.location.Query()
	s.Equal(provider+"-id", q.Get("client_id"))
	s.Equal("code", q.Get("response_type"))
	s.Equal("S256", q.Get("code_challenge_method"))
	s.Equal("https://poke.example.com/api/v1/account/oauth/"+provider+"/callback", q.Get("redirect_uri"))
	f.challenge = q.Get("code_challenge")
	cookie := r.cookie(controllers.OAuthCookie)
	s.Require().NotNil(cookie)
	s.True(cookie.HttpOnly)
	s.True(cookie.Secure)
	s.Equal(http.SameSiteLaxMode, cookie.SameSite)
	return cookie, q.Get("state")
}

// oauth runs a whole sign-in and returns the final redirect.
func (s *AccountTestSuite) oauth(f *fakeProvider, provider string) redirect {
	cookie, state := s.start(f, provider)
	r := s.browse("/api/v1/account/oauth/"+provider+"/callback?code=good-code&state="+state, cookie)
	s.Equal("https://poke.example.com/account", r.location.Scheme+"://"+r.location.Host+r.location.Path)
	s.Equal(-1, r.cookie(controllers.OAuthCookie).MaxAge, "the attempt works once")
	return r
}

func (s *AccountTestSuite) oauthSignIn(f *fakeProvider, provider string) *http.Cookie {
	r := s.oauth(f, provider)
	s.Require().Empty(r.location.RawQuery)
	session := r.cookie(controllers.SessionCookie)
	s.Require().NotNil(session)
	return session
}

func (s *AccountTestSuite) oauthFails(r redirect, code string) {
	s.Equal(code, r.location.Query().Get("oauthError"))
	s.Nil(r.cookie(controllers.SessionCookie))
}

func (s *AccountTestSuite) account(session *http.Cookie) models.AccountResponse {
	r := s.do(http.MethodGet, "/api/v1/account", nil, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	return r.account(s)
}

func (s *AccountTestSuite) countUsers() int64 {
	var n int64
	models.DB.Model(&models.User{}).Where("email = ?", s.email).Count(&n)
	return n
}

// --- Tests ---

func (s *AccountTestSuite) TestOAuthFromTheLANHostMovesToThePublicSite() {
	s.withProviders()
	r := s.browseHost("poke.lan", "/api/v1/account/oauth/google/start")
	s.Equal("https://poke.example.com/account", r.location.String())
	s.Nil(r.cookie(controllers.OAuthCookie))
}

func (s *AccountTestSuite) TestOAuthCreatesAnAccount() {
	for _, provider := range []string{"google", "github"} {
		s.Run(provider, func() {
			f := s.withProviders()
			f.email = strings.ToUpper(s.email)
			s.Require().NoError(models.DB.Where("email = ?", s.email).Delete(&models.User{}).Error)
			got := s.account(s.oauthSignIn(f, provider))
			s.Equal(s.email, got.Email)
			s.False(got.HasPassword)
			s.Equal([]string{provider}, got.Providers)
			s.Empty(s.sender.Sent(), "the provider already verified the address")

			// A provider login stays with its account when its address changes.
			f.email = "renamed-" + s.email
			s.Equal(s.email, s.account(s.oauthSignIn(f, provider)).Email)
			s.EqualValues(1, s.countUsers())
		})
	}
}

func (s *AccountTestSuite) TestOAuthJoinsAnAccountIfTheProviderOwnsTheAddress() {
	f := s.withProviders()
	s.signUp("pikachu-123")
	got := s.account(s.oauthSignIn(f, "google"))
	s.Equal([]string{"google"}, got.Providers)
	s.True(got.HasPassword)
	s.EqualValues(1, s.countUsers())
	r := s.do(http.MethodPost, "/api/v1/account/login", models.LoginRequest{Email: s.email, Password: "pikachu-123"}, nil)
	s.Equal(http.StatusOK, r.code, "the password still works")
}

// An address can change hands after the provider checked it, so a login with
// it must not get in to the new owner's account.
func (s *AccountTestSuite) TestOAuthKeepsFormerAddressOwnersOut() {
	f := s.withProviders()
	f.hostedDomain = ""
	session := s.signUp("pikachu-123")
	for _, provider := range []string{"google", "github"} {
		s.oauthFails(s.oauth(f, provider), "exists")
	}
	s.Empty(s.account(session).Providers)
}

func (s *AccountTestSuite) TestOAuthFinishesAnUnfinishedSignUp() {
	f := s.withProviders()
	r := s.do(http.MethodPost, "/api/v1/account/register", models.EmailRequest{Email: s.email}, nil)
	s.Require().Equal(http.StatusAccepted, r.code)
	s.oauthSignIn(f, "github")
	var user models.User
	s.Require().NoError(models.DB.Where("email = ?", s.email).Take(&user).Error)
	s.NotNil(user.EmailVerifiedAt)
}

func (s *AccountTestSuite) TestOAuthDeletesExpiredRows() {
	f := s.withProviders()
	old := s.oauthSignIn(f, "google")
	sessions := func() (n int64) {
		models.DB.Model(&models.Session{}).Where("user_id IN (?)",
			models.DB.Model(&models.User{}).Select("id").Where("email = ?", s.email)).Count(&n)
		return n
	}
	s.Require().NoError(models.DB.Model(&models.Session{}).Where("user_id IN (?)",
		models.DB.Model(&models.User{}).Select("id").Where("email = ?", s.email)).
		Update("expires_at", time.Now().Add(-time.Hour)).Error)
	s.oauthSignIn(f, "google")
	s.EqualValues(1, sessions())
	s.Equal(http.StatusUnauthorized, s.do(http.MethodGet, "/api/v1/account", nil, old).code)
}

func (s *AccountTestSuite) TestOAuthAdoptsExistingSubscription() {
	f := s.withProviders()
	s.Require().NoError(models.DB.Create(&models.Subscriber{
		Email: s.email, Status: models.SubscriberConfirmed, UnsubscribeToken: uuid.NewString(),
	}).Error)
	s.Equal(models.NewsletterSubscribed, s.account(s.oauthSignIn(f, "google")).Newsletter)
}

func (s *AccountTestSuite) TestOAuthRefusesUnverifiedEmail() {
	f := s.withProviders()
	s.signUp("pikachu-123")
	f.verified = false
	for _, provider := range []string{"google", "github"} {
		s.oauthFails(s.oauth(f, provider), "unverified")
	}
	var n int64
	models.DB.Model(&models.Identity{}).Where("subject IN ?", []string{f.subject, strconv.FormatInt(f.githubID, 10)}).Count(&n)
	s.Zero(n)
}

func (s *AccountTestSuite) TestOAuthChecksStateAndCode() {
	f := s.withProviders()
	const callback = "/api/v1/account/oauth/google/callback"

	cookie, state := s.start(f, "google")
	s.oauthFails(s.browse(callback+"?code=good-code&state=forged", cookie), "expired")
	s.oauthFails(s.browse(callback+"?code=good-code&state="+state), "expired")
	s.oauthFails(s.browse("/api/v1/account/oauth/github/callback?code=good-code&state="+state, cookie), "expired")
	s.oauthFails(s.browse(callback+"?error=access_denied&state="+state, cookie), "cancelled")
	s.oauthFails(s.browse(callback+"?code=bad-code&state="+state, cookie), "failed")

	// A code issued for another attempt fails the PKCE check.
	s.start(f, "google")
	s.oauthFails(s.browse(callback+"?code=good-code&state="+state, cookie), "failed")
	s.Zero(s.countUsers())
}

func (s *AccountTestSuite) TestOAuthProviderDown() {
	f := s.withProviders()
	cookie, state := s.start(f, "google")
	f.server.Close()
	s.oauthFails(s.browse("/api/v1/account/oauth/google/callback?code=good-code&state="+state, cookie), "failed")
}

func (s *AccountTestSuite) TestProvidersListAndUnconfigured() {
	providers := func() []string {
		r := s.do(http.MethodGet, "/api/v1/account/providers", nil, nil)
		s.Require().Equal(http.StatusOK, r.code)
		var resp models.ProvidersResponse
		s.Require().NoError(json.Unmarshal([]byte(r.body), &resp))
		return resp.Providers
	}
	s.Equal([]string{}, providers(), "none are configured by default")
	s.oauthFails(s.browse("/api/v1/account/oauth/google/start"), "unavailable")
	s.withProviders()
	s.Equal([]string{"google", "github"}, providers())
	s.oauthFails(s.browse("/api/v1/account/oauth/myspace/start"), "unavailable")
}

func (s *AccountTestSuite) TestPasswordlessAccount() {
	f := s.withProviders()
	session := s.oauthSignIn(f, "google")

	r := s.do(http.MethodPost, "/api/v1/account/login", models.LoginRequest{Email: s.email, Password: "pikachu-123"}, nil)
	s.Equal(http.StatusUnauthorized, r.code)

	for _, body := range []models.DeleteAccountRequest{{}, {Password: "pikachu-123"}, {Email: "wrong@example.com"}} {
		r = s.do(http.MethodDelete, "/api/v1/account", body, session)
		s.Equal(http.StatusUnauthorized, r.code)
	}
	r = s.do(http.MethodDelete, "/api/v1/account", models.DeleteAccountRequest{Email: " " + strings.ToUpper(s.email)}, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.Zero(s.countUsers())
	var n int64
	models.DB.Model(&models.Identity{}).Where("subject = ?", f.subject).Count(&n)
	s.Zero(n, "deleting the account unlinks the provider")
}

func (s *AccountTestSuite) TestAccountWithPasswordCannotBeDeletedByEmail() {
	session := s.signUp("pikachu-123")
	r := s.do(http.MethodDelete, "/api/v1/account", models.DeleteAccountRequest{Email: s.email}, session)
	s.Equal(http.StatusUnauthorized, r.code)
}
