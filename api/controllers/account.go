package controllers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/JacobPotter/poke-db/api/accounts"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/gin-gonic/gin"
)

// --- Config: cookie and context keys ---

// SessionCookie names the cookie that holds the session token. It is scoped
// to the API's path, HttpOnly, and SameSite=Lax, which together with the JSON
// body requirement keeps other sites from making signed-in requests.
const SessionCookie = "pokedb_session"

const (
	sessionCookiePath = "/api/"
	userContextKey    = "accounts.user"
)

// --- Wiring: handler, service and rate limits ---

// AccountHandler serves sign-up, sign-in, password reset and the account page.
type AccountHandler struct {
	svc *accounts.Service
	// emails limits requests that send email (sign-up and reset) per client IP.
	emails *keyedLimiter
	// logins limits sign-ins per client IP, and loginsPerPair per address and
	// IP, so one client can't guess quickly. loginsPerEmail is the looser limit
	// on an address from everywhere: it slows a botnet down, but one client
	// can't use it up and lock the owner out.
	logins         *keyedLimiter
	loginsPerPair  *keyedLimiter
	loginsPerEmail *keyedLimiter
	// links limits uses of password links per client IP.
	links *keyedLimiter
	// passwordChecks limits password checks by a signed-in account.
	passwordChecks *keyedLimiter
}

// NewAccountHandler returns a handler. svc may be nil when email isn't
// configured, in which case every endpoint returns 503.
func NewAccountHandler(svc *accounts.Service) *AccountHandler {
	return &AccountHandler{
		svc: svc,
		// 5 emails per client IP per hour, and 30 a minute overall.
		emails: newKeyedLimiter(12*time.Minute, 5, 2*time.Second, 30),
		// 10 tries, then one every 30s per IP; 20 a second overall.
		logins: newKeyedLimiter(30*time.Second, 10, 50*time.Millisecond, 100),
		// 10 tries, then one a minute per address and IP.
		loginsPerPair: newKeyedLimiter(time.Minute, 10, time.Millisecond, 10_000),
		// 100 tries, then 10 a minute per address.
		loginsPerEmail: newKeyedLimiter(6*time.Second, 100, time.Millisecond, 10_000),
		// 10 tries, then one every 30s per IP; 20 a second overall.
		links: newKeyedLimiter(30*time.Second, 10, 50*time.Millisecond, 100),
		// 10 tries, then one a minute per account.
		passwordChecks: newKeyedLimiter(time.Minute, 10, time.Millisecond, 10_000),
	}
}

// --- Transport: middleware ---

// Available answers 503 when accounts aren't configured, sets no-store on
// every account response, and requires a JSON body on writes: a cross-site
// form can't send one, and a cross-site script can't without a CORS preflight.
func (h *AccountHandler) Available(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if h.svc == nil {
		respond(c, http.StatusServiceUnavailable, "Accounts aren't available right now.")
		c.Abort()
		return
	}
	if c.Request.Method != http.MethodGet && c.ContentType() != "application/json" {
		respond(c, http.StatusUnsupportedMediaType, "Send a JSON body.")
		c.Abort()
		return
	}
	c.Next()
}

// RequireSession answers 401 unless the request carries a valid session
// cookie, and otherwise puts the account in the request context.
func (h *AccountHandler) RequireSession(c *gin.Context) {
	token, _ := c.Cookie(SessionCookie)
	user, err := h.svc.Authenticate(c.Request.Context(), token)
	switch {
	case errors.Is(err, accounts.ErrNoSession):
		if token != "" {
			h.clearCookie(c)
		}
		respond(c, http.StatusUnauthorized, "Sign in to see your account.")
		c.Abort()
		return
	case err != nil:
		slog.ErrorContext(c.Request.Context(), "account session lookup failed", "error", err)
		respond(c, http.StatusInternalServerError, "Something went wrong. Try again later.")
		c.Abort()
		return
	}
	c.Set(userContextKey, user)
	c.Next()
}

// --- Logic: sign-up and password links ---

// Register starts sign-up by emailing a link that sets the password.
//
// @Summary Create an account
//
// @Description Emails a link to the address that sets the account's password. If the address already has an account, it emails a password reset link instead. The response is the same either way.
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param data body models.EmailRequest true "Email address"
//
// @Success 202 {object} models.MessageResponse
//
// @Failure 400 {object} models.MessageResponse
//
// @Failure 429 {object} models.MessageResponse
//
// @Failure 503 {object} models.MessageResponse
//
// @Router /account/register [post]
func (h *AccountHandler) Register(c *gin.Context) {
	h.sendLink(c, h.svc.Register, "Check your inbox for a link to choose your password.")
}

// RequestPasswordReset emails a password reset link.
//
// @Summary Reset a forgotten password
//
// @Description Emails a password reset link if the address has an account. The response is the same either way.
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param data body models.EmailRequest true "Email address"
//
// @Success 202 {object} models.MessageResponse
//
// @Failure 400 {object} models.MessageResponse
//
// @Failure 429 {object} models.MessageResponse
//
// @Failure 503 {object} models.MessageResponse
//
// @Router /account/password-reset [post]
func (h *AccountHandler) RequestPasswordReset(c *gin.Context) {
	h.sendLink(c, h.svc.RequestPasswordReset, "If that address has an account, we've emailed it a reset link.")
}

func (h *AccountHandler) sendLink(c *gin.Context, send func(context.Context, string) error, ok string) {
	if !h.emails.Allow(c.ClientIP()) {
		respond(c, http.StatusTooManyRequests, "Too many requests. Try again later.")
		return
	}
	var req models.EmailRequest
	if !decodeJSON(c, &req) {
		return
	}
	err := send(c.Request.Context(), req.Email)
	switch {
	case errors.Is(err, accounts.ErrInvalidEmail):
		respond(c, http.StatusBadRequest, "Enter one valid email address.")
	case err != nil:
		slog.ErrorContext(c.Request.Context(), "account email failed", "error", err)
		respond(c, http.StatusInternalServerError, "Something went wrong. Try again later.")
	default:
		respond(c, http.StatusAccepted, ok)
	}
}

// SetPassword sets the password with the token from a sign-up or reset email,
// and signs the browser in.
//
// @Summary Set a password from an emailed link
//
// @Description Finishes sign-up or a password reset. Signs out every other session and sets the session cookie.
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param data body models.SetPasswordRequest true "Token from the email and the new password"
//
// @Success 200 {object} models.AccountResponse
//
// @Failure 400 {object} models.MessageResponse
//
// @Failure 410 {object} models.MessageResponse "The link expired"
//
// @Failure 429 {object} models.MessageResponse
//
// @Router /account/password [post]
func (h *AccountHandler) SetPassword(c *gin.Context) {
	var req models.SetPasswordRequest
	if !decodeJSON(c, &req) {
		return
	}
	if !h.links.Allow(c.ClientIP()) {
		respond(c, http.StatusTooManyRequests, "Too many attempts. Try again in a minute.")
		return
	}
	token, user, err := h.svc.SetPassword(c.Request.Context(), req.Token, req.Password)
	switch {
	case errors.Is(err, accounts.ErrWeakPassword):
		respond(c, http.StatusBadRequest, passwordRule)
	case errors.Is(err, accounts.ErrInvalidToken):
		respond(c, http.StatusBadRequest, "This link is invalid or was already used.")
	case errors.Is(err, accounts.ErrTokenExpired):
		respond(c, http.StatusGone, "This link expired. Ask for a new one.")
	case err != nil:
		slog.ErrorContext(c.Request.Context(), "account set password failed", "error", err)
		respond(c, http.StatusInternalServerError, "Something went wrong. Try again later.")
	default:
		h.setCookie(c, token)
		h.writeAccount(c, user)
	}
}

var passwordRule = "Choose a password of " + strconv.Itoa(accounts.MinPasswordLength) + " to " +
	strconv.Itoa(accounts.MaxPasswordLength) + " characters."

// --- Logic: sign-in and sign-out ---

// Login checks an email and password and sets the session cookie.
//
// @Summary Sign in
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param data body models.LoginRequest true "Email and password"
//
// @Success 200 {object} models.AccountResponse
//
// @Failure 401 {object} models.MessageResponse
//
// @Failure 429 {object} models.MessageResponse
//
// @Router /account/login [post]
func (h *AccountHandler) Login(c *gin.Context) {
	var req models.LoginRequest
	if !decodeJSON(c, &req) {
		return
	}
	email := normalizedKey(req.Email)
	if !h.logins.Allow(c.ClientIP()) || !h.loginsPerPair.Allow(email+" "+c.ClientIP()) ||
		!h.loginsPerEmail.Allow(email) {
		respond(c, http.StatusTooManyRequests, "Too many sign-in attempts. Try again in a minute.")
		return
	}
	token, user, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	switch {
	case errors.Is(err, accounts.ErrInvalidCredentials):
		respond(c, http.StatusUnauthorized, "Wrong email or password.")
	case err != nil:
		slog.ErrorContext(c.Request.Context(), "account login failed", "error", err)
		respond(c, http.StatusInternalServerError, "Something went wrong. Try again later.")
	default:
		h.setCookie(c, token)
		h.writeAccount(c, user)
	}
}

// Logout ends this browser's session.
//
// @Summary Sign out
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Success 200 {object} models.MessageResponse
//
// @Router /account/logout [post]
func (h *AccountHandler) Logout(c *gin.Context) {
	token, _ := c.Cookie(SessionCookie)
	if err := h.svc.Logout(c.Request.Context(), token); err != nil {
		slog.ErrorContext(c.Request.Context(), "account logout failed", "error", err)
		respond(c, http.StatusInternalServerError, "Something went wrong. Try again later.")
		return
	}
	h.clearCookie(c)
	respond(c, http.StatusOK, "You're signed out.")
}

// --- Logic: the signed-in account ---

// Get returns the signed-in account.
//
// @Summary Get the signed-in account
//
// @Tags account
//
// @Produce json
//
// @Success 200 {object} models.AccountResponse
//
// @Failure 401 {object} models.MessageResponse
//
// @Router /account [get]
func (h *AccountHandler) Get(c *gin.Context) {
	h.writeAccount(c, currentUser(c))
}

// SetNewsletter subscribes the account's address to the weekly newsletter,
// or unsubscribes it.
//
// @Summary Subscribe or unsubscribe the account
//
// @Description The account's address is verified, so subscribing takes effect at once, without a confirmation email.
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param data body models.NewsletterPreferenceRequest true "Whether to get the newsletter"
//
// @Success 200 {object} models.AccountResponse
//
// @Failure 401 {object} models.MessageResponse
//
// @Router /account/newsletter [put]
func (h *AccountHandler) SetNewsletter(c *gin.Context) {
	var req models.NewsletterPreferenceRequest
	if !decodeJSON(c, &req) {
		return
	}
	user := currentUser(c)
	if err := h.svc.SetNewsletter(c.Request.Context(), user, req.Subscribed); err != nil {
		slog.ErrorContext(c.Request.Context(), "account newsletter change failed", "error", err)
		respond(c, http.StatusInternalServerError, "Something went wrong. Try again later.")
		return
	}
	h.writeAccount(c, user)
}

// Delete deletes the signed-in account after checking its password, or its
// address if it has no password.
//
// @Summary Delete the account
//
// @Description Deletes the account, its sessions, its linked sign-in providers, and its newsletter subscription and delivery records. Send the password, or the account's email address if it has no password.
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param data body models.DeleteAccountRequest true "The account's password, or its email address if it has none"
//
// @Success 200 {object} models.MessageResponse
//
// @Failure 401 {object} models.MessageResponse
//
// @Failure 429 {object} models.MessageResponse
//
// @Router /account [delete]
func (h *AccountHandler) Delete(c *gin.Context) {
	var req models.DeleteAccountRequest
	if !decodeJSON(c, &req) {
		return
	}
	user := currentUser(c)
	if !h.allowPasswordCheck(c) {
		return
	}
	err := h.svc.Delete(c.Request.Context(), user, req)
	switch {
	case errors.Is(err, accounts.ErrInvalidCredentials):
		message := "That password is wrong."
		if user.PasswordHash == "" {
			message = "That isn't this account's email address."
		}
		respond(c, http.StatusUnauthorized, message)
	case err != nil:
		slog.ErrorContext(c.Request.Context(), "account delete failed", "error", err)
		respond(c, http.StatusInternalServerError, "Something went wrong. Try again later.")
	default:
		h.clearCookie(c)
		respond(c, http.StatusOK, "Your account is deleted.")
	}
}

// --- Helpers: cookies and responses ---

func (h *AccountHandler) writeAccount(c *gin.Context, user models.User) {
	h.writeAccountStatus(c, http.StatusOK, user)
}

func (h *AccountHandler) writeAccountStatus(c *gin.Context, status int, user models.User) {
	account, err := h.svc.Account(c.Request.Context(), user)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "account load failed", "error", err)
		respond(c, http.StatusInternalServerError, "Something went wrong. Try again later.")
		return
	}
	c.JSON(status, account)
}

func (h *AccountHandler) setCookie(c *gin.Context, token string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     sessionCookiePath,
		MaxAge:   int(accounts.SessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.svc.SecureCookies(c.Request.Host),
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *AccountHandler) clearCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     SessionCookie,
		Path:     sessionCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.svc.SecureCookies(c.Request.Host),
		SameSite: http.SameSiteLaxMode,
	})
}

func currentUser(c *gin.Context) models.User {
	return c.MustGet(userContextKey).(models.User)
}

// normalizedKey is the rate-limit key for an address as typed.
func normalizedKey(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
