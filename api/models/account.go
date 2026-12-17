package models

import "time"

// User is a PokeDB account. A row without a PasswordHash is a sign-up whose
// owner hasn't followed the emailed link yet: setting a password through that
// link is what proves the address, so a verified account always has one.
type User struct {
	ID    uint   `gorm:"primaryKey"`
	Email string `gorm:"uniqueIndex;not null"`
	// PasswordHash is an argon2id hash in PHC string format, or empty until the
	// owner sets a password from the emailed link.
	PasswordHash    string
	EmailVerifiedAt *time.Time
	// PasswordTokenHash is the SHA-256 of the latest sign-up or reset link's
	// token; the token itself only exists in the email. It is cleared once used.
	PasswordTokenHash      string `gorm:"index"`
	PasswordTokenSentAt    *time.Time
	PasswordTokenExpiresAt *time.Time
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

// Session is one signed-in browser. The cookie holds a random token and only
// its SHA-256 is stored, so a database leak doesn't hand out sessions.
type Session struct {
	ID        uint      `gorm:"primaryKey"`
	TokenHash string    `gorm:"uniqueIndex;not null"`
	UserID    uint      `gorm:"index;not null"`
	User      *User     `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	ExpiresAt time.Time `gorm:"index;not null"`
	CreatedAt time.Time
}

// EmailRequest is the body of POST /account/register and
// POST /account/password-reset.
type EmailRequest struct {
	Email string `json:"email" example:"ash@example.com"`
}

// SetPasswordRequest is the body of POST /account/password: the token from a
// sign-up or reset email and the new password.
type SetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// LoginRequest is the body of POST /account/login.
type LoginRequest struct {
	Email    string `json:"email" example:"ash@example.com"`
	Password string `json:"password"`
}

// DeleteAccountRequest is the body of DELETE /account. The password is asked
// again so a borrowed, signed-in browser can't delete the account.
type DeleteAccountRequest struct {
	Password string `json:"password"`
}

// NewsletterPreferenceRequest is the body of PUT /account/newsletter.
type NewsletterPreferenceRequest struct {
	Subscribed bool `json:"subscribed"`
}

// NewsletterState is an account's newsletter subscription as the site shows it.
type NewsletterState string

const (
	// NewsletterNone means the address has never subscribed.
	NewsletterNone NewsletterState = "none"
	// NewsletterPending means a confirmation email is waiting to be clicked.
	NewsletterPending NewsletterState = "pending"
	// NewsletterSubscribed means the address gets the weekly email.
	NewsletterSubscribed NewsletterState = "subscribed"
	// NewsletterUnsubscribed means the address opted out.
	NewsletterUnsubscribed NewsletterState = "unsubscribed"
)

// AccountResponse is the signed-in account.
type AccountResponse struct {
	Email      string          `json:"email" example:"ash@example.com"`
	CreatedAt  time.Time       `json:"createdAt"`
	Newsletter NewsletterState `json:"newsletter" enums:"none,pending,subscribed,unsubscribed"`
}
