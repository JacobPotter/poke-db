package controllers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/JacobPotter/poke-db/api/mail"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/newsletter"
	"github.com/JacobPotter/poke-db/api/routes"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
)

type NewsletterTestSuite struct {
	suite.Suite
	router *gin.Engine
	sender *mail.MemorySender
	email  string
}

func TestNewsletterSuite(t *testing.T) {
	suite.Run(t, new(NewsletterTestSuite))
}

func (s *NewsletterTestSuite) SetupTest() {
	models.ConnectDatabase()
	s.sender = &mail.MemorySender{}
	svc, err := newsletter.NewService(models.DB, s.sender, "https://poke.example.com")
	s.Require().NoError(err)
	s.router = routes.SetupRouter(models.DB, nil, nil, routes.WithNewsletter(svc))
	s.email = "trainer-" + uuid.NewString() + "@example.com"
	email := s.email
	s.T().Cleanup(func() { models.DB.Where("email = ?", email).Delete(&models.Subscriber{}) })
}

func (s *NewsletterTestSuite) post(router *gin.Engine, path, contentType, body string) (int, string) {
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	router.ServeHTTP(w, req)
	var resp models.MessageResponse
	s.Require().NoError(json.Unmarshal(w.Body.Bytes(), &resp), w.Body.String())
	return w.Code, resp.Message
}

func (s *NewsletterTestSuite) postJSON(path string, body any) (int, string) {
	raw, err := json.Marshal(body)
	s.Require().NoError(err)
	return s.post(s.router, path, "application/json", string(raw))
}

var confirmTokenPattern = regexp.MustCompile(`newsletter\?confirm=([A-Za-z0-9_-]+)`)

func (s *NewsletterTestSuite) TestSubscribeConfirmUnsubscribe() {
	code, _ := s.postJSON("/api/v1/newsletter/subscribe", models.SubscribeRequest{Email: s.email})
	s.Equal(http.StatusAccepted, code)
	sent := s.sender.Sent()
	s.Require().Len(sent, 1)
	match := confirmTokenPattern.FindStringSubmatch(sent[0].Text)
	s.Require().NotNil(match)

	code, _ = s.postJSON("/api/v1/newsletter/confirm", models.NewsletterTokenRequest{Token: match[1]})
	s.Equal(http.StatusOK, code)

	// A second sign-up looks identical to the first but sends nothing.
	code, _ = s.postJSON("/api/v1/newsletter/subscribe", models.SubscribeRequest{Email: s.email})
	s.Equal(http.StatusAccepted, code)
	s.Len(s.sender.Sent(), 1)

	var sub models.Subscriber
	s.Require().NoError(models.DB.Where("email = ?", s.email).Take(&sub).Error)
	s.Equal(models.SubscriberConfirmed, sub.Status)

	// RFC 8058 one-click: token in the URL, form body from the mail app.
	code, _ = s.post(s.router, "/api/v1/newsletter/unsubscribe?token="+sub.UnsubscribeToken,
		"application/x-www-form-urlencoded", "List-Unsubscribe=One-Click")
	s.Equal(http.StatusOK, code)
	s.Require().NoError(models.DB.Where("email = ?", s.email).Take(&sub).Error)
	s.Equal(models.SubscriberUnsubscribed, sub.Status)

	// The site's unsubscribe page sends JSON.
	code, _ = s.postJSON("/api/v1/newsletter/unsubscribe", models.NewsletterTokenRequest{Token: sub.UnsubscribeToken})
	s.Equal(http.StatusOK, code)
}

func (s *NewsletterTestSuite) TestBadRequests() {
	code, _ := s.postJSON("/api/v1/newsletter/subscribe", models.SubscribeRequest{Email: "not an email"})
	s.Equal(http.StatusBadRequest, code)
	code, _ = s.post(s.router, "/api/v1/newsletter/subscribe", "application/json", `{"email":"a@example.com","admin":true}`)
	s.Equal(http.StatusBadRequest, code, "unknown fields are rejected")
	code, _ = s.post(s.router, "/api/v1/newsletter/subscribe", "text/plain", `a@example.com`)
	s.Equal(http.StatusBadRequest, code)
	code, _ = s.post(s.router, "/api/v1/newsletter/subscribe", "application/json",
		`{"email":"`+strings.Repeat("a", 5000)+`@example.com"}`)
	s.Equal(http.StatusBadRequest, code, "oversized bodies are rejected")

	code, _ = s.postJSON("/api/v1/newsletter/confirm", models.NewsletterTokenRequest{Token: "nope"})
	s.Equal(http.StatusBadRequest, code)
	code, _ = s.postJSON("/api/v1/newsletter/unsubscribe", models.NewsletterTokenRequest{Token: "nope"})
	s.Equal(http.StatusBadRequest, code)
	s.Empty(s.sender.Sent())
}

func (s *NewsletterTestSuite) TestSubscribeIsRateLimitedPerIP() {
	codes := make([]int, 0, 6)
	for range 6 {
		code, _ := s.postJSON("/api/v1/newsletter/subscribe", models.SubscribeRequest{Email: s.email})
		codes = append(codes, code)
	}
	s.Equal([]int{202, 202, 202, 202, 202, 429}, codes)
}

func (s *NewsletterTestSuite) TestDisabledWithoutService() {
	router := routes.SetupRouter(models.DB, nil, nil)
	for _, path := range []string{"subscribe", "confirm", "unsubscribe"} {
		code, _ := s.post(router, "/api/v1/newsletter/"+path, "application/json", `{}`)
		s.Equal(http.StatusServiceUnavailable, code, path)
	}
}
