package controllers

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/newsletter"
	"github.com/gin-gonic/gin"
)

// maxNewsletterBody caps request bodies; they hold one address or token.
const maxNewsletterBody = 4 << 10

// NewsletterHandler serves sign-up, confirmation and unsubscribe.
type NewsletterHandler struct {
	svc     *newsletter.Service
	limiter *keyedLimiter
}

// NewNewsletterHandler returns a handler. svc may be nil when email isn't
// configured, in which case every endpoint returns 503.
func NewNewsletterHandler(svc *newsletter.Service) *NewsletterHandler {
	return &NewsletterHandler{
		svc: svc,
		// 5 sign-ups per client IP per hour, and 30 a minute overall.
		limiter: newKeyedLimiter(12*time.Minute, 5, 2*time.Second, 30),
	}
}

// Subscribe starts double opt-in for an email address.
//
// @Summary Subscribe to the weekly newsletter
//
// @Description Emails a confirmation link to the address. The response is the same whether or not the address is already subscribed.
//
// @Tags newsletter
//
// @Accept json
//
// @Produce json
//
// @Param data body models.SubscribeRequest true "Email address"
//
// @Success 202 {object} models.MessageResponse
//
// @Failure 400 {object} models.MessageResponse
//
// @Failure 429 {object} models.MessageResponse
//
// @Failure 503 {object} models.MessageResponse
//
// @Router /newsletter/subscribe [post]
func (h *NewsletterHandler) Subscribe(c *gin.Context) {
	if !h.available(c) {
		return
	}
	if !h.limiter.Allow(c.ClientIP()) {
		respond(c, http.StatusTooManyRequests, "Too many sign-ups. Try again later.")
		return
	}
	var req models.SubscribeRequest
	if !decodeJSON(c, &req) {
		return
	}
	err := h.svc.Subscribe(c.Request.Context(), req.Email)
	switch {
	case errors.Is(err, newsletter.ErrInvalidEmail):
		respond(c, http.StatusBadRequest, "Enter one valid email address.")
	case err != nil:
		slog.ErrorContext(c.Request.Context(), "newsletter subscribe failed", "error", err)
		respond(c, http.StatusServiceUnavailable, "We couldn't send the confirmation email. Try again later.")
	default:
		respond(c, http.StatusAccepted, "Check your inbox for a confirmation link.")
	}
}

// Confirm completes double opt-in with the token from the confirmation email.
//
// @Summary Confirm a newsletter subscription
//
// @Tags newsletter
//
// @Accept json
//
// @Produce json
//
// @Param data body models.NewsletterTokenRequest true "Confirmation token"
//
// @Success 200 {object} models.MessageResponse
//
// @Failure 400 {object} models.MessageResponse
//
// @Failure 410 {object} models.MessageResponse "The link expired"
//
// @Router /newsletter/confirm [post]
func (h *NewsletterHandler) Confirm(c *gin.Context) {
	if !h.available(c) {
		return
	}
	var req models.NewsletterTokenRequest
	if !decodeJSON(c, &req) {
		return
	}
	err := h.svc.Confirm(c.Request.Context(), req.Token)
	switch {
	case errors.Is(err, newsletter.ErrInvalidToken):
		respond(c, http.StatusBadRequest, "This confirmation link is invalid.")
	case errors.Is(err, newsletter.ErrTokenExpired):
		respond(c, http.StatusGone, "This confirmation link expired. Sign up again to get a new one.")
	case err != nil:
		slog.ErrorContext(c.Request.Context(), "newsletter confirm failed", "error", err)
		respond(c, http.StatusInternalServerError, "Something went wrong. Try again later.")
	default:
		respond(c, http.StatusOK, "You're subscribed! Look out for the next Pokémon of the Week.")
	}
}

// Unsubscribe stops the weekly email. Mail apps call it with ?token= and the
// RFC 8058 form body List-Unsubscribe=One-Click; the site sends a JSON body.
//
// @Summary Unsubscribe from the weekly newsletter
//
// @Tags newsletter
//
// @Accept json
//
// @Accept x-www-form-urlencoded
//
// @Produce json
//
// @Param token query string false "Unsubscribe token (one-click unsubscribe)"
//
// @Param data body models.NewsletterTokenRequest false "Unsubscribe token"
//
// @Success 200 {object} models.MessageResponse
//
// @Failure 400 {object} models.MessageResponse
//
// @Router /newsletter/unsubscribe [post]
func (h *NewsletterHandler) Unsubscribe(c *gin.Context) {
	if !h.available(c) {
		return
	}
	token := c.Query("token")
	if token == "" {
		var req models.NewsletterTokenRequest
		if !decodeJSON(c, &req) {
			return
		}
		token = req.Token
	}
	err := h.svc.Unsubscribe(c.Request.Context(), token)
	switch {
	case errors.Is(err, newsletter.ErrInvalidToken):
		respond(c, http.StatusBadRequest, "This unsubscribe link is invalid.")
	case err != nil:
		slog.ErrorContext(c.Request.Context(), "newsletter unsubscribe failed", "error", err)
		respond(c, http.StatusInternalServerError, "Something went wrong. Try again later.")
	default:
		respond(c, http.StatusOK, "You're unsubscribed and won't get any more emails.")
	}
}

func (h *NewsletterHandler) available(c *gin.Context) bool {
	if h.svc == nil {
		respond(c, http.StatusServiceUnavailable, "The newsletter isn't available right now.")
		return false
	}
	return true
}

// decodeJSON reads one small JSON object with no unknown fields, writing a
// 400 response and returning false otherwise.
func decodeJSON(c *gin.Context, target any) bool {
	if !strings.HasPrefix(c.ContentType(), "application/json") {
		respond(c, http.StatusBadRequest, "Send a JSON body.")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxNewsletterBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		respond(c, http.StatusBadRequest, "Send a JSON body.")
		return false
	}
	return true
}

func respond(c *gin.Context, status int, message string) {
	c.JSON(status, models.MessageResponse{Message: message})
}
