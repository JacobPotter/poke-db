package controllers

import (
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/JacobPotter/poke-db/api/accounts"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/gin-gonic/gin"
)

// --- Config: the sign-in attempt cookie and error codes ---

const (
	// OAuthCookie names the cookie that remembers a sign-in attempt while the
	// browser is at the provider. SameSite=Lax still sends it on the redirect
	// back, which is a top-level GET.
	OAuthCookie = "pokedb_oauth"

	oauthCookiePath = "/api/v1/account/oauth/"
	oauthCookieTTL  = 10 * time.Minute
)

// Codes in /account?oauthError=, which the page turns into messages.
const (
	oauthCancelled   = "cancelled"
	oauthExpired     = "expired"
	oauthUnverified  = "unverified"
	oauthFailed      = "failed"
	oauthUnavailable = "unavailable"
	oauthBusy        = "busy"
	oauthTaken       = "taken"
	oauthExists      = "exists"
)

// --- Logic: sign-in with Google or GitHub ---

// Providers lists the sign-in providers that are configured.
//
// @Summary List sign-in providers
//
// @Tags account
//
// @Produce json
//
// @Success 200 {object} models.ProvidersResponse
//
// @Failure 503 {object} models.MessageResponse
//
// @Router /account/providers [get]
func (h *AccountHandler) Providers(c *gin.Context) {
	c.JSON(http.StatusOK, models.ProvidersResponse{Providers: h.svc.Providers()})
}

// StartOAuth sends the browser to a provider to sign in.
//
// @Summary Sign in with Google or GitHub
//
// @Description Open this in the browser. It redirects to the provider, which redirects back to the callback. If the provider isn't configured it redirects to /account?oauthError=unavailable.
//
// @Tags account
//
// @Param provider path string true "Sign-in provider" Enums(google, github)
//
// @Success 302
//
// @Router /account/oauth/{provider}/start [get]
func (h *AccountHandler) StartOAuth(c *gin.Context) {
	// Providers return to the public site, which wouldn't get a cookie set under
	// another name, such as the LAN host. Start again over there.
	if !h.svc.IsPublicHost(c.Request.Host) {
		h.redirectToAccount(c, false, "")
		return
	}
	flow, providerURL, err := h.svc.StartOAuth(c.Param("provider"))
	if err != nil {
		h.oauthError(c, false, err)
		return
	}
	h.setOAuthCookie(c, formatOAuthCookie(flow), oauthCookieTTL)
	c.Redirect(http.StatusFound, providerURL)
}

// StartLink begins linking a provider to the signed-in account. It needs the
// password, so someone at an unattended browser can't add their own login.
//
// @Summary Link Google or GitHub
//
// @Description Returns the address to open in the browser. Needs the password if the account has one.
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param provider path string true "Sign-in provider" Enums(google, github)
//
// @Param data body models.LinkProviderRequest true "The account's password"
//
// @Success 200 {object} models.LinkProviderResponse
//
// @Failure 401 {object} models.MessageResponse
//
// @Failure 404 {object} models.MessageResponse
//
// @Failure 429 {object} models.MessageResponse
//
// @Router /account/identities/{provider} [post]
func (h *AccountHandler) StartLink(c *gin.Context) {
	var req models.LinkProviderRequest
	if !decodeJSON(c, &req) || !h.allowPasswordCheck(c) {
		return
	}
	// As in StartOAuth, the attempt has to start on the public site.
	if !h.svc.IsPublicHost(c.Request.Host) {
		target := h.svc.AccountURL(url.Values{"tab": {"settings"}})
		c.JSON(http.StatusOK, models.LinkProviderResponse{URL: target})
		return
	}
	flow, providerURL, err := h.svc.StartLink(currentUser(c), c.Param("provider"), req.Password)
	if err != nil {
		h.settingsError(c, err)
		return
	}
	h.setOAuthCookie(c, formatOAuthCookie(flow), oauthCookieTTL)
	c.JSON(http.StatusOK, models.LinkProviderResponse{URL: providerURL})
}

// OAuthCallback finishes a provider sign-in, sets the session cookie and
// returns to the account page.
//
// @Summary Finish signing in with Google or GitHub
//
// @Description The provider redirects here. Signs in to the account linked to the provider login, or creates one with its verified email address. If that address already has an account, the login is linked to it only if the provider vouches that the person still owns the address (Gmail and Google Workspace). Always redirects to /account, with an oauthError code (cancelled, expired, unverified, failed, unavailable, busy, exists or taken) if it didn't work.
//
// @Tags account
//
// @Param provider path string true "Sign-in provider" Enums(google, github)
//
// @Param code query string false "Authorization code"
//
// @Param state query string false "State from the start of the sign-in"
//
// @Param error query string false "Set when the person declined"
//
// @Success 302
//
// @Router /account/oauth/{provider}/callback [get]
func (h *AccountHandler) OAuthCallback(c *gin.Context) {
	cookie, _ := c.Cookie(OAuthCookie)
	h.setOAuthCookie(c, "", -1) // Each attempt works once.

	// The state proves this browser started the sign-in, so another site can't
	// sign someone in to an account that isn't theirs.
	flow, ok := parseOAuthCookie(cookie)
	if !ok || flow.Provider != c.Param("provider") ||
		subtle.ConstantTimeCompare([]byte(flow.State), []byte(c.Query("state"))) != 1 {
		h.redirectToAccount(c, flow.Link, oauthExpired)
		return
	}
	if reason := c.Query("error"); reason != "" {
		if reason == "access_denied" {
			h.redirectToAccount(c, flow.Link, oauthCancelled)
			return
		}
		slog.WarnContext(c.Request.Context(), "sign-in provider returned an error",
			"provider", flow.Provider, "error", reason)
		h.redirectToAccount(c, flow.Link, oauthFailed)
		return
	}
	if !h.logins.Allow(c.ClientIP()) {
		h.redirectToAccount(c, flow.Link, oauthBusy)
		return
	}
	if flow.Link {
		h.finishLink(c, flow)
		return
	}
	token, _, err := h.svc.FinishOAuth(c.Request.Context(), flow, c.Query("code"))
	if err != nil {
		h.oauthError(c, false, err)
		return
	}
	h.setCookie(c, token)
	h.redirectToAccount(c, false, "")
}

// finishLink links the provider to the account signed in to this browser.
func (h *AccountHandler) finishLink(c *gin.Context, flow accounts.OAuthFlow) {
	session, _ := c.Cookie(SessionCookie)
	user, err := h.svc.Authenticate(c.Request.Context(), session)
	if errors.Is(err, accounts.ErrNoSession) {
		h.redirectToAccount(c, false, oauthExpired)
		return
	}
	if err == nil {
		err = h.svc.LinkOAuth(c.Request.Context(), user, flow, c.Query("code"))
	}
	if err != nil {
		h.oauthError(c, true, err)
		return
	}
	h.redirectToAccount(c, true, "")
}

// --- Helpers: the attempt cookie and redirects ---

const oauthLinkMark = "link"

func formatOAuthCookie(flow accounts.OAuthFlow) string {
	parts := []string{flow.Provider, flow.State, flow.Verifier}
	if flow.Link {
		parts = append(parts, oauthLinkMark)
	}
	return strings.Join(parts, ".")
}

func parseOAuthCookie(value string) (accounts.OAuthFlow, bool) {
	parts := strings.Split(value, ".")
	link := len(parts) == 4 && parts[3] == oauthLinkMark
	if (len(parts) != 3 && !link) || parts[1] == "" || parts[2] == "" {
		return accounts.OAuthFlow{}, false
	}
	return accounts.OAuthFlow{Provider: parts[0], State: parts[1], Verifier: parts[2], Link: link}, true
}

// setOAuthCookie stores a sign-in attempt; a negative ttl deletes it.
func (h *AccountHandler) setOAuthCookie(c *gin.Context, value string, ttl time.Duration) {
	maxAge := int(ttl.Seconds())
	if ttl < 0 {
		maxAge = -1
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     OAuthCookie,
		Value:    value,
		Path:     oauthCookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.svc.SecureCookies(c.Request.Host),
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *AccountHandler) oauthError(c *gin.Context, settings bool, err error) {
	switch {
	case errors.Is(err, accounts.ErrUnknownProvider):
		h.redirectToAccount(c, settings, oauthUnavailable)
	case errors.Is(err, accounts.ErrIdentityTaken):
		h.redirectToAccount(c, settings, oauthTaken)
	case errors.Is(err, accounts.ErrAccountExists):
		h.redirectToAccount(c, settings, oauthExists)
	case errors.Is(err, accounts.ErrUnverifiedEmail):
		h.redirectToAccount(c, settings, oauthUnverified)
	default:
		slog.ErrorContext(c.Request.Context(), "provider sign-in failed", "provider", c.Param("provider"), "error", err)
		h.redirectToAccount(c, settings, oauthFailed)
	}
}

// redirectToAccount returns the browser to the account page, on its settings
// tab if settings is set, with an error code if code isn't empty.
func (h *AccountHandler) redirectToAccount(c *gin.Context, settings bool, code string) {
	query := url.Values{}
	if settings {
		query.Set("tab", "settings")
	}
	if code != "" {
		query.Set("oauthError", code)
	}
	c.Redirect(http.StatusFound, h.svc.AccountURL(query))
}
