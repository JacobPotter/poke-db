package models

import "time"

// User is a PokeDB account. EmailVerifiedAt is nil until the owner proves the
// address, by setting a password from the emailed link or by signing in with a
// provider that has verified it.
type User struct {
	ID    uint   `gorm:"primaryKey"`
	Email string `gorm:"uniqueIndex;not null"`
	// PasswordHash is an argon2id hash in PHC string format. It is empty until
	// the owner sets a password from an emailed link, so also for accounts that
	// only sign in with a provider.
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

// Identity links a Google or GitHub login to an account. Subject is the
// provider's permanent ID for the person; Email is the address it had when it
// was linked. No provider tokens are stored.
type Identity struct {
	ID        uint   `gorm:"primaryKey"`
	UserID    uint   `gorm:"index;not null"`
	User      *User  `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Provider  string `gorm:"uniqueIndex:idx_identities_provider_subject;not null"`
	Subject   string `gorm:"uniqueIndex:idx_identities_provider_subject;not null"`
	Email     string `gorm:"not null"`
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
// again so a borrowed, signed-in browser can't delete the account. An account
// without a password sends its email address instead.
type DeleteAccountRequest struct {
	Password string `json:"password,omitempty"`
	Email    string `json:"email,omitempty" example:"ash@example.com"`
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
	// HasPassword is false for accounts that only sign in with a provider.
	HasPassword bool `json:"hasPassword"`
	// Providers are the linked sign-in providers.
	Providers []string `json:"providers" example:"google,github"`
}

// ProvidersResponse lists the sign-in providers the site offers.
type ProvidersResponse struct {
	Providers []string `json:"providers" example:"google,github"`
}
