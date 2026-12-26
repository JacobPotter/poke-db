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
	// PendingEmail is a new address waiting for its emailed link to be used.
	// EmailTokenHash is the SHA-256 of that link's token.
	PendingEmail        string
	EmailTokenHash      string `gorm:"index"`
	EmailTokenSentAt    *time.Time
	EmailTokenExpiresAt *time.Time
	// DisplayName, AvatarSpeciesID and FavoriteSpeciesID are the profile. The
	// species have no foreign key, so reseeding Pokémon data can't be blocked
	// by an account; a species that is gone reads as not chosen.
	DisplayName       string
	AvatarSpeciesID   *uint
	FavoriteSpeciesID *uint
	CreatedAt         time.Time
	UpdatedAt         time.Time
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
// was linked, which can differ from the account's. No provider tokens are stored.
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
	// PendingEmail is a new address that hasn't been confirmed yet.
	PendingEmail string `json:"pendingEmail,omitempty"`
	DisplayName  string `json:"displayName" example:"Ash"`
	// Avatar and Favorite are the Pokémon chosen on the profile, if any.
	Avatar   *ProfilePokemon `json:"avatar"`
	Favorite *ProfilePokemon `json:"favorite"`
}

// ProfilePokemon is a Pokémon chosen on a profile.
type ProfilePokemon struct {
	ID        uint   `json:"id" example:"25"`
	Name      string `json:"name" example:"pikachu"`
	SpriteURL string `json:"spriteUrl" example:"/api/v1/assets/sprites/25.png"`
}

// ProfileRequest is the body of PUT /account/profile. It replaces the whole
// profile: null clears a Pokémon and an empty name clears the name.
type ProfileRequest struct {
	DisplayName       string `json:"displayName" example:"Ash"`
	AvatarSpeciesID   *uint  `json:"avatarSpeciesId" example:"25"`
	FavoriteSpeciesID *uint  `json:"favoriteSpeciesId" example:"1"`
}

// ChangePasswordRequest is the body of PUT /account/password.
// CurrentPassword is left out when the account has no password yet.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword,omitempty"`
	NewPassword     string `json:"newPassword"`
}

// ChangeEmailRequest is the body of POST /account/email. Password is left out
// when the account has none.
type ChangeEmailRequest struct {
	Email    string `json:"email" example:"ash@example.com"`
	Password string `json:"password,omitempty"`
}

// ConfirmEmailRequest is the body of POST /account/email/confirm.
type ConfirmEmailRequest struct {
	Token string `json:"token"`
}

// LinkProviderRequest is the body of POST /account/identities/{provider}.
// Password is left out when the account has none.
type LinkProviderRequest struct {
	Password string `json:"password,omitempty"`
}

// LinkProviderResponse is where to send the browser to link a provider.
type LinkProviderResponse struct {
	URL string `json:"url"`
}

// AccountExport is everything stored about an account, without secrets such
// as password hashes and session tokens.
type AccountExport struct {
	ExportedAt      time.Time        `json:"exportedAt"`
	Email           string           `json:"email"`
	EmailVerifiedAt *time.Time       `json:"emailVerifiedAt"`
	PendingEmail    string           `json:"pendingEmail,omitempty"`
	CreatedAt       time.Time        `json:"createdAt"`
	UpdatedAt       time.Time        `json:"updatedAt"`
	HasPassword     bool             `json:"hasPassword"`
	DisplayName     string           `json:"displayName"`
	Avatar          *ProfilePokemon  `json:"avatar"`
	Favorite        *ProfilePokemon  `json:"favorite"`
	Providers       []ExportIdentity `json:"providers"`
	Sessions        []ExportSession  `json:"sessions"`
	Newsletter      ExportNewsletter `json:"newsletter"`
}

// ExportIdentity is a linked sign-in provider in an AccountExport.
type ExportIdentity struct {
	Provider string    `json:"provider"`
	Subject  string    `json:"subject"`
	Email    string    `json:"email"`
	LinkedAt time.Time `json:"linkedAt"`
}

// ExportSession is a signed-in browser in an AccountExport.
type ExportSession struct {
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// ExportNewsletter is the newsletter subscription in an AccountExport.
type ExportNewsletter struct {
	Status      NewsletterState  `json:"status"`
	SignedUpAt  *time.Time       `json:"signedUpAt,omitempty"`
	ConfirmedAt *time.Time       `json:"confirmedAt,omitempty"`
	Deliveries  []ExportDelivery `json:"deliveries"`
}

// ExportDelivery is one newsletter email that was sent to the account.
type ExportDelivery struct {
	WeekStart string    `json:"weekStart" example:"2026-12-14"`
	Subject   string    `json:"subject"`
	SentAt    time.Time `json:"sentAt"`
}

// ProvidersResponse lists the sign-in providers the site offers.
type ProvidersResponse struct {
	Providers []string `json:"providers" example:"google,github"`
}
