package controllers

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/JacobPotter/poke-db/api/accounts"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/gin-gonic/gin"
)

// --- Logic: profile ---

// SetProfile replaces the account's profile.
//
// @Summary Save the profile
//
// @Description Replaces the display name, avatar and favorite Pokémon. Pokémon are species IDs; null clears one.
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param data body models.ProfileRequest true "The whole profile"
//
// @Success 200 {object} models.AccountResponse
//
// @Failure 400 {object} models.MessageResponse
//
// @Failure 401 {object} models.MessageResponse
//
// @Router /account/profile [put]
func (h *AccountHandler) SetProfile(c *gin.Context) {
	var req models.ProfileRequest
	if !decodeJSON(c, &req) {
		return
	}
	user, err := h.svc.SetProfile(c.Request.Context(), currentUser(c), req)
	h.settled(c, user, err)
}

// --- Logic: password and email address ---

// ChangePassword changes the password, or sets the first one.
//
// @Summary Change the password
//
// @Description Needs the current password, unless the account has none because it only signs in with a provider. Signs out every other session.
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param data body models.ChangePasswordRequest true "Current and new password"
//
// @Success 200 {object} models.AccountResponse
//
// @Failure 400 {object} models.MessageResponse
//
// @Failure 401 {object} models.MessageResponse
//
// @Failure 429 {object} models.MessageResponse
//
// @Router /account/password [put]
func (h *AccountHandler) ChangePassword(c *gin.Context) {
	var req models.ChangePasswordRequest
	if !decodeJSON(c, &req) || !h.allowPasswordCheck(c) {
		return
	}
	token, _ := c.Cookie(SessionCookie)
	user, err := h.svc.ChangePassword(c.Request.Context(), currentUser(c), token, req)
	h.settled(c, user, err)
}

// ChangeEmail emails a link to a new address.
//
// @Summary Change the email address
//
// @Description Emails a link to the new address; the account keeps its old address until the link is used. Needs the password if the account has one.
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param data body models.ChangeEmailRequest true "New address and password"
//
// @Success 202 {object} models.AccountResponse
//
// @Failure 400 {object} models.MessageResponse
//
// @Failure 401 {object} models.MessageResponse
//
// @Failure 429 {object} models.MessageResponse
//
// @Failure 503 {object} models.MessageResponse
//
// @Router /account/email [post]
func (h *AccountHandler) ChangeEmail(c *gin.Context) {
	var req models.ChangeEmailRequest
	if !decodeJSON(c, &req) || !h.allowPasswordCheck(c) {
		return
	}
	user := currentUser(c)
	email, err := h.svc.CheckEmailChange(user, req)
	if err != nil {
		h.settingsError(c, err)
		return
	}
	// After the check, so typos don't use up the few emails an IP may send.
	if !h.emails.Allow(c.ClientIP()) {
		respond(c, http.StatusTooManyRequests, "Too many requests. Try again later.")
		return
	}
	if user, err = h.svc.SendEmailChange(c.Request.Context(), user, email); err != nil {
		slog.ErrorContext(c.Request.Context(), "account email failed", "error", err)
		respond(c, http.StatusServiceUnavailable, "We couldn't send the email. Try again later.")
		return
	}
	h.writeAccountStatus(c, http.StatusAccepted, user)
}

// CancelEmail drops a pending change of address.
//
// @Summary Cancel a change of email address
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Success 200 {object} models.AccountResponse
//
// @Failure 401 {object} models.MessageResponse
//
// @Router /account/email [delete]
func (h *AccountHandler) CancelEmail(c *gin.Context) {
	user, err := h.svc.CancelEmailChange(c.Request.Context(), currentUser(c))
	h.settled(c, user, err)
}

// ConfirmEmail finishes a change of address from the emailed link. It needs a
// session of the account that asked for the change.
//
// @Summary Confirm a new email address
//
// @Description Uses the token from the email, signed in to the account that asked. The newsletter subscription moves to the new address and other sessions are signed out.
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param data body models.ConfirmEmailRequest true "Token from the email"
//
// @Success 200 {object} models.MessageResponse
//
// @Failure 400 {object} models.MessageResponse
//
// @Failure 401 {object} models.MessageResponse
//
// @Failure 403 {object} models.MessageResponse "The link is for another account"
//
// @Failure 409 {object} models.MessageResponse "Another account has the address"
//
// @Failure 410 {object} models.MessageResponse "The link expired"
//
// @Router /account/email/confirm [post]
func (h *AccountHandler) ConfirmEmail(c *gin.Context) {
	var req models.ConfirmEmailRequest
	if !decodeJSON(c, &req) {
		return
	}
	session, _ := c.Cookie(SessionCookie)
	if err := h.svc.ConfirmEmailChange(c.Request.Context(), currentUser(c), session, req.Token); err != nil {
		h.settingsError(c, err)
		return
	}
	respond(c, http.StatusOK, "Your account now uses this email address.")
}

// --- Logic: linked providers ---

// Unlink removes a sign-in provider from the account.
//
// @Summary Unlink a sign-in provider
//
// @Tags account
//
// @Accept json
//
// @Produce json
//
// @Param provider path string true "Sign-in provider" Enums(google, github)
//
// @Success 200 {object} models.AccountResponse
//
// @Failure 401 {object} models.MessageResponse
//
// @Failure 404 {object} models.MessageResponse
//
// @Failure 409 {object} models.MessageResponse "It is the only way to sign in"
//
// @Router /account/identities/{provider} [delete]
func (h *AccountHandler) Unlink(c *gin.Context) {
	user := currentUser(c)
	h.settled(c, user, h.svc.Unlink(c.Request.Context(), user, c.Param("provider")))
}

// --- Logic: data export ---

// Export downloads the account's data.
//
// @Summary Download the account's data
//
// @Description Everything stored about the account as a JSON file, without secrets such as password hashes and session tokens.
//
// @Tags account
//
// @Produce json
//
// @Success 200 {object} models.AccountExport
//
// @Failure 401 {object} models.MessageResponse
//
// @Router /account/export [get]
func (h *AccountHandler) Export(c *gin.Context) {
	export, err := h.svc.Export(c.Request.Context(), currentUser(c))
	if err != nil {
		h.settingsError(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="pokedb-account.json"`)
	c.IndentedJSON(http.StatusOK, export)
}

// --- Helpers: rate limits and responses ---

// allowPasswordCheck answers 429 when the account's password has been tried
// too often.
func (h *AccountHandler) allowPasswordCheck(c *gin.Context) bool {
	if h.passwordChecks.Allow(strconv.FormatUint(uint64(currentUser(c).ID), 10)) {
		return true
	}
	respond(c, http.StatusTooManyRequests, "Too many attempts. Try again in a minute.")
	return false
}

// settled answers a settings change with the updated account or its error.
func (h *AccountHandler) settled(c *gin.Context, user models.User, err error) {
	if err != nil {
		h.settingsError(c, err)
		return
	}
	h.writeAccount(c, user)
}

var nameRule = "Use a name of at most " + strconv.Itoa(accounts.MaxDisplayNameLength) + " characters."

// settingsErrors maps the service's errors to responses.
var settingsErrors = []struct {
	err     error
	status  int
	message string
}{
	{accounts.ErrInvalidName, http.StatusBadRequest, nameRule},
	{accounts.ErrUnknownPokemon, http.StatusBadRequest, "That Pokémon isn't in the Pokédex."},
	{accounts.ErrInvalidCredentials, http.StatusUnauthorized, "That password is wrong."},
	{accounts.ErrWeakPassword, http.StatusBadRequest, passwordRule},
	{accounts.ErrInvalidEmail, http.StatusBadRequest, "Enter one valid email address."},
	{accounts.ErrSameEmail, http.StatusBadRequest, "That's already your address."},
	{accounts.ErrWrongAccount, http.StatusForbidden,
		"This link is for another account. Sign out, sign in to that one and open the link again."},
	{accounts.ErrUnknownProvider, http.StatusNotFound, "That way to sign in isn't available right now."},
	{accounts.ErrEmailTaken, http.StatusConflict, "Another account already uses that address."},
	{accounts.ErrInvalidToken, http.StatusBadRequest, "This link is invalid or was already used."},
	{accounts.ErrTokenExpired, http.StatusGone, "This link expired. Ask for a new one."},
	{accounts.ErrNotLinked, http.StatusNotFound, "That provider isn't linked to your account."},
	{accounts.ErrLastSignIn, http.StatusConflict, "Set a password first, or you couldn't sign in again."},
}

func (h *AccountHandler) settingsError(c *gin.Context, err error) {
	for _, known := range settingsErrors {
		if errors.Is(err, known.err) {
			respond(c, known.status, known.message)
			return
		}
	}
	slog.ErrorContext(c.Request.Context(), "account request failed", "route", c.FullPath(), "error", err)
	respond(c, http.StatusInternalServerError, "Something went wrong. Try again later.")
}
