package controllers_test

import (
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/JacobPotter/poke-db/api/accounts"
	"github.com/JacobPotter/poke-db/api/controllers"
	"github.com/JacobPotter/poke-db/api/mail"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/routes"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
)

type AccountTestSuite struct {
	suite.Suite
	router *gin.Engine
	sender *mail.MemorySender
	email  string
}

func TestAccountSuite(t *testing.T) {
	suite.Run(t, new(AccountTestSuite))
}

func (s *AccountTestSuite) SetupTest() {
	models.ConnectDatabase()
	s.sender = &mail.MemorySender{}
	svc, err := accounts.NewService(models.DB, s.sender, "https://poke.example.com")
	s.Require().NoError(err)
	s.router = routes.SetupRouter(models.DB, nil, nil, routes.WithAccounts(svc))
	s.email = "trainer-" + uuid.NewString() + "@example.com"
	email := s.email
	s.T().Cleanup(func() {
		models.DB.Where("user_id IN (?)", models.DB.Model(&models.User{}).Select("id").Where("email = ?", email)).
			Delete(&models.Session{})
		models.DB.Where("email = ?", email).Delete(&models.User{})
		models.DB.Where("email = ?", email).Delete(&models.Subscriber{})
	})
}

// --- Helpers: requests, cookies and emailed links ---

type accountResult struct {
	code    int
	body    string
	cookies []*http.Cookie
}

func (r accountResult) message(s *AccountTestSuite) string {
	var resp models.MessageResponse
	s.Require().NoError(json.Unmarshal([]byte(r.body), &resp), r.body)
	return resp.Message
}

func (r accountResult) account(s *AccountTestSuite) models.AccountResponse {
	var resp models.AccountResponse
	s.Require().NoError(json.Unmarshal([]byte(r.body), &resp), r.body)
	return resp
}

func (r accountResult) session() *http.Cookie {
	for _, c := range r.cookies {
		if c.Name == controllers.SessionCookie {
			return c
		}
	}
	return nil
}

func (s *AccountTestSuite) do(method, path string, body any, session *http.Cookie) accountResult {
	var reader *strings.Reader
	if body == nil {
		reader = strings.NewReader("{}")
	} else {
		raw, err := json.Marshal(body)
		s.Require().NoError(err)
		reader = strings.NewReader(string(raw))
	}
	req, _ := http.NewRequest(method, path, reader)
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	if session != nil {
		req.AddCookie(&http.Cookie{Name: session.Name, Value: session.Value})
	}
	w := httptest.NewRecorder()
	s.router.ServeHTTP(w, req)
	return accountResult{code: w.Code, body: w.Body.String(), cookies: w.Result().Cookies()}
}

var passwordTokenPattern = regexp.MustCompile(`/account\?password=([A-Za-z0-9_-]+)`)

// lastLink returns the token in the newest email and its subject.
func (s *AccountTestSuite) lastLink() (token, subject string) {
	sent := s.sender.Sent()
	s.Require().NotEmpty(sent)
	msg := sent[len(sent)-1]
	s.Equal(s.email, msg.To)
	match := passwordTokenPattern.FindStringSubmatch(msg.Text)
	s.Require().NotNil(match, msg.Text)
	s.Contains(msg.HTML, match[0], "the HTML part has the same link")
	return match[1], msg.Subject
}

// signUp registers s.email with password and returns the session cookie.
func (s *AccountTestSuite) signUp(password string) *http.Cookie {
	r := s.do(http.MethodPost, "/api/v1/account/register", models.EmailRequest{Email: s.email}, nil)
	s.Require().Equal(http.StatusAccepted, r.code, r.body)
	token, subject := s.lastLink()
	s.Equal("Finish creating your PokeDB account", subject)
	r = s.do(http.MethodPost, "/api/v1/account/password", models.SetPasswordRequest{Token: token, Password: password}, nil)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	cookie := r.session()
	s.Require().NotNil(cookie)
	s.True(cookie.HttpOnly)
	s.True(cookie.Secure, "the site is https")
	s.Equal(http.SameSiteLaxMode, cookie.SameSite)
	s.Equal("/api/", cookie.Path)
	return cookie
}

// --- Tests ---

func (s *AccountTestSuite) TestSignUpSignInAndOut() {
	session := s.signUp("pikachu-123")

	r := s.do(http.MethodGet, "/api/v1/account", nil, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.Equal(s.email, r.account(s).Email)
	s.Equal(models.NewsletterNone, r.account(s).Newsletter)

	var user models.User
	s.Require().NoError(models.DB.Where("email = ?", s.email).Take(&user).Error)
	s.NotNil(user.EmailVerifiedAt)
	s.True(strings.HasPrefix(user.PasswordHash, "$argon2id$v=19$"), user.PasswordHash)
	s.Empty(user.PasswordTokenHash, "the link works once")

	r = s.do(http.MethodPost, "/api/v1/account/logout", nil, session)
	s.Equal(http.StatusOK, r.code)
	s.Equal(-1, r.session().MaxAge, "the cookie is cleared")
	r = s.do(http.MethodGet, "/api/v1/account", nil, session)
	s.Equal(http.StatusUnauthorized, r.code)

	r = s.do(http.MethodPost, "/api/v1/account/login",
		models.LoginRequest{Email: "  " + strings.ToUpper(s.email), Password: "pikachu-123"}, nil)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.NotNil(r.session())

	r = s.do(http.MethodPost, "/api/v1/account/login", models.LoginRequest{Email: s.email, Password: "wrong-password"}, nil)
	s.Equal(http.StatusUnauthorized, r.code)
	s.Equal("Wrong email or password.", r.message(s))
	r = s.do(http.MethodPost, "/api/v1/account/login",
		models.LoginRequest{Email: "nobody-" + uuid.NewString() + "@example.com", Password: "pikachu-123"}, nil)
	s.Equal(http.StatusUnauthorized, r.code)
	s.Equal("Wrong email or password.", r.message(s), "unknown addresses look like wrong passwords")
}

func (s *AccountTestSuite) TestUnfinishedSignUpCannotSignIn() {
	r := s.do(http.MethodPost, "/api/v1/account/register", models.EmailRequest{Email: s.email}, nil)
	s.Require().Equal(http.StatusAccepted, r.code)
	r = s.do(http.MethodPost, "/api/v1/account/login", models.LoginRequest{Email: s.email, Password: ""}, nil)
	s.Equal(http.StatusUnauthorized, r.code)

	// Registering again within the cooldown sends nothing more.
	r = s.do(http.MethodPost, "/api/v1/account/register", models.EmailRequest{Email: s.email}, nil)
	s.Equal(http.StatusAccepted, r.code)
	s.Len(s.sender.Sent(), 1)
}

func (s *AccountTestSuite) TestRegisteringATakenAddressSendsAResetLink() {
	s.signUp("pikachu-123")
	models.DB.Model(&models.User{}).Where("email = ?", s.email).Update("password_token_sent_at", nil)

	r := s.do(http.MethodPost, "/api/v1/account/register", models.EmailRequest{Email: s.email}, nil)
	s.Equal(http.StatusAccepted, r.code, "the response doesn't reveal the account")
	_, subject := s.lastLink()
	s.Equal("You already have a PokeDB account", subject)

	r = s.do(http.MethodPost, "/api/v1/account/login", models.LoginRequest{Email: s.email, Password: "pikachu-123"}, nil)
	s.Equal(http.StatusOK, r.code, "the old password still works until the link is used")
}

func (s *AccountTestSuite) TestPasswordReset() {
	oldSession := s.signUp("pikachu-123")
	models.DB.Model(&models.User{}).Where("email = ?", s.email).Update("password_token_sent_at", nil)

	r := s.do(http.MethodPost, "/api/v1/account/password-reset", models.EmailRequest{Email: s.email}, nil)
	s.Require().Equal(http.StatusAccepted, r.code)
	token, subject := s.lastLink()
	s.Equal("Reset your PokeDB password", subject)

	r = s.do(http.MethodPost, "/api/v1/account/password", models.SetPasswordRequest{Token: token, Password: "short"}, nil)
	s.Equal(http.StatusBadRequest, r.code)
	s.Contains(r.message(s), "8 to 128 characters")

	r = s.do(http.MethodPost, "/api/v1/account/password", models.SetPasswordRequest{Token: token, Password: "raichu-456"}, nil)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.NotNil(r.session())

	r = s.do(http.MethodGet, "/api/v1/account", nil, oldSession)
	s.Equal(http.StatusUnauthorized, r.code, "a reset signs out other sessions")
	r = s.do(http.MethodPost, "/api/v1/account/password", models.SetPasswordRequest{Token: token, Password: "raichu-789"}, nil)
	s.Equal(http.StatusBadRequest, r.code, "the link works once")
	r = s.do(http.MethodPost, "/api/v1/account/login", models.LoginRequest{Email: s.email, Password: "pikachu-123"}, nil)
	s.Equal(http.StatusUnauthorized, r.code)
	r = s.do(http.MethodPost, "/api/v1/account/login", models.LoginRequest{Email: s.email, Password: "raichu-456"}, nil)
	s.Equal(http.StatusOK, r.code)
}

func (s *AccountTestSuite) TestResetForUnknownAddressSendsNothing() {
	r := s.do(http.MethodPost, "/api/v1/account/password-reset", models.EmailRequest{Email: s.email}, nil)
	s.Equal(http.StatusAccepted, r.code)
	s.Empty(s.sender.Sent())
	var count int64
	models.DB.Model(&models.User{}).Where("email = ?", s.email).Count(&count)
	s.Zero(count, "a reset doesn't create an account")
}

func (s *AccountTestSuite) TestExpiredLink() {
	r := s.do(http.MethodPost, "/api/v1/account/register", models.EmailRequest{Email: s.email}, nil)
	s.Require().Equal(http.StatusAccepted, r.code)
	token, _ := s.lastLink()
	models.DB.Model(&models.User{}).Where("email = ?", s.email).
		Update("password_token_expires_at", time.Now().Add(-time.Minute))
	r = s.do(http.MethodPost, "/api/v1/account/password", models.SetPasswordRequest{Token: token, Password: "pikachu-123"}, nil)
	s.Equal(http.StatusGone, r.code)
}

func (s *AccountTestSuite) TestNewsletterAdoptsExistingSubscription() {
	// An email-only subscription made before the account existed.
	s.Require().NoError(models.DB.Create(&models.Subscriber{
		Email: s.email, Status: models.SubscriberPending, UnsubscribeToken: uuid.NewString(),
	}).Error)
	session := s.signUp("pikachu-123")

	r := s.do(http.MethodGet, "/api/v1/account", nil, session)
	s.Equal(models.NewsletterPending, r.account(s).Newsletter)

	r = s.do(http.MethodPut, "/api/v1/account/newsletter", models.NewsletterPreferenceRequest{Subscribed: true}, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.Equal(models.NewsletterSubscribed, r.account(s).Newsletter)
	var count int64
	models.DB.Model(&models.Subscriber{}).Where("email = ?", s.email).Count(&count)
	s.EqualValues(1, count, "the account adopts the row instead of adding one")

	r = s.do(http.MethodPut, "/api/v1/account/newsletter", models.NewsletterPreferenceRequest{Subscribed: false}, session)
	s.Equal(models.NewsletterUnsubscribed, r.account(s).Newsletter)
	r = s.do(http.MethodPut, "/api/v1/account/newsletter", models.NewsletterPreferenceRequest{Subscribed: true}, session)
	s.Equal(models.NewsletterSubscribed, r.account(s).Newsletter)
	s.Len(s.sender.Sent(), 1, "a verified account subscribes without a confirmation email")
}

func (s *AccountTestSuite) TestDeleteAccount() {
	session := s.signUp("pikachu-123")
	r := s.do(http.MethodPut, "/api/v1/account/newsletter", models.NewsletterPreferenceRequest{Subscribed: true}, session)
	s.Require().Equal(http.StatusOK, r.code)
	var sub models.Subscriber
	s.Require().NoError(models.DB.Where("email = ?", s.email).Take(&sub).Error)
	issue := models.NewsletterIssue{
		WeekStart: time.Date(2500, 1, 4, 0, 0, 0, 0, time.UTC).AddDate(0, 0, 7*rand.IntN(1_000_000)), PokemonSpeciesID: 1, Subject: "test", Content: []byte(`{}`),
	}
	s.Require().NoError(models.DB.Create(&issue).Error)
	s.T().Cleanup(func() { models.DB.Delete(&issue) })
	s.Require().NoError(models.DB.Create(&models.NewsletterDelivery{IssueID: issue.ID, SubscriberID: sub.ID}).Error)

	r = s.do(http.MethodDelete, "/api/v1/account", models.DeleteAccountRequest{Password: "wrong-password"}, session)
	s.Equal(http.StatusUnauthorized, r.code)

	r = s.do(http.MethodDelete, "/api/v1/account", models.DeleteAccountRequest{Password: "pikachu-123"}, session)
	s.Require().Equal(http.StatusOK, r.code, r.body)
	s.Equal(-1, r.session().MaxAge)

	var users, subs, deliveries, sessions int64
	models.DB.Model(&models.User{}).Where("email = ?", s.email).Count(&users)
	models.DB.Model(&models.Subscriber{}).Where("email = ?", s.email).Count(&subs)
	models.DB.Model(&models.NewsletterDelivery{}).Where("subscriber_id = ?", sub.ID).Count(&deliveries)
	models.DB.Model(&models.Session{}).Where("token_hash <> '' AND user_id NOT IN (?)",
		models.DB.Model(&models.User{}).Select("id")).Count(&sessions)
	s.Zero(users)
	s.Zero(subs)
	s.Zero(deliveries)
	s.Zero(sessions)
	r = s.do(http.MethodGet, "/api/v1/account", nil, session)
	s.Equal(http.StatusUnauthorized, r.code)
}

func (s *AccountTestSuite) TestWritesNeedJSON() {
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/account/login",
		strings.NewReader("email=a%40example.com&password=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	s.router.ServeHTTP(w, req)
	s.Equal(http.StatusUnsupportedMediaType, w.Code, "a cross-site form post is refused")
}

func (s *AccountTestSuite) TestRegisterIsRateLimitedPerIP() {
	codes := make([]int, 0, 6)
	for range 6 {
		r := s.do(http.MethodPost, "/api/v1/account/register", models.EmailRequest{Email: s.email}, nil)
		codes = append(codes, r.code)
	}
	s.Equal([]int{202, 202, 202, 202, 202, 429}, codes)
}

func (s *AccountTestSuite) TestLoginIsRateLimitedPerAddress() {
	codes := make([]int, 0, 11)
	for range 11 {
		r := s.do(http.MethodPost, "/api/v1/account/login", models.LoginRequest{Email: s.email, Password: "guess-1234"}, nil)
		codes = append(codes, r.code)
	}
	s.Equal(http.StatusTooManyRequests, codes[10])
}

func (s *AccountTestSuite) TestDisabledWithoutService() {
	router := routes.SetupRouter(models.DB, nil, nil)
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/account", nil)
	router.ServeHTTP(w, req)
	s.Equal(http.StatusServiceUnavailable, w.Code)
}
