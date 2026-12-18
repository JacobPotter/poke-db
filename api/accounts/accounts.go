// Package accounts runs PokeDB accounts: sign-up and password reset by emailed
// link, password sign-in, Google and GitHub sign-in, cookie sessions, the
// account's newsletter subscription, profile and settings, data export, and
// account deletion.
//
// Sign-up starts with an email address only. The emailed link leads to a page
// that sets the password, so an account only gets a password once its owner
// has proved the address, and nobody can pre-register someone else's address
// with a password they know. A sign-in provider's verified address proves it
// the same way, so those accounts have no password until they set one.
package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	pokemail "github.com/JacobPotter/poke-db/api/mail"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/newsletter"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// --- Config: lifetimes, cooldowns and errors ---

const (
	// SignupLinkTTL is how long the link that finishes sign-up works.
	SignupLinkTTL = 24 * time.Hour
	// ResetLinkTTL is how long a password reset link works.
	ResetLinkTTL = time.Hour
	// EmailCooldown stops repeated requests from mailing an address more than
	// once in this window.
	EmailCooldown = 10 * time.Minute
	// SessionTTL is how long a sign-in lasts.
	SessionTTL = 30 * 24 * time.Hour
)

var (
	// ErrInvalidEmail means the address isn't one bare email address.
	ErrInvalidEmail = newsletter.ErrInvalidEmail
	// ErrWeakPassword means the password is too short or too long.
	ErrWeakPassword = fmt.Errorf("accounts: password must be %d to %d characters", MinPasswordLength, MaxPasswordLength)
	// ErrInvalidCredentials means the email and password don't match an account.
	ErrInvalidCredentials = errors.New("accounts: wrong email or password")
	// ErrInvalidToken means no account has this link's token, or it was used.
	ErrInvalidToken = errors.New("accounts: invalid or already used link")
	// ErrTokenExpired means the link is older than its TTL.
	ErrTokenExpired = errors.New("accounts: link expired")
	// ErrNoSession means the session cookie is missing, unknown or expired.
	ErrNoSession = errors.New("accounts: not signed in")
)

// --- Wiring: the service and its dependencies ---

// Service manages accounts. Construct it with NewService.
type Service struct {
	db        *gorm.DB
	mail      pokemail.Sender
	baseURL   *url.URL
	providers []Provider
	now       func() time.Time
}

// Option configures optional features of the Service.
type Option func(*Service)

// WithProviders turns on sign-in with these providers.
func WithProviders(providers ...Provider) Option {
	return func(s *Service) { s.providers = providers }
}

// NewService returns a Service. baseURL is the public site address that links
// in emails point to, such as https://poke.example.com. Session cookies are
// marked Secure when it is https.
func NewService(db *gorm.DB, sender pokemail.Sender, baseURL string, opts ...Option) (*Service, error) {
	if db == nil || sender == nil {
		return nil, errors.New("accounts: database and mail sender are required")
	}
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("accounts: NEWSLETTER_BASE_URL must be an absolute http(s) URL")
	}
	s := &Service{db: db, mail: sender, baseURL: u, now: time.Now}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

// SecureCookies reports whether session cookies need HTTPS.
func (s *Service) SecureCookies() bool { return s.baseURL.Scheme == "https" }

// --- Logic: sign-up and password reset links ---

// Register starts sign-up: it emails a link that sets the password. If the
// address already has an account it emails a reset link instead. The result is
// the same either way, so callers can't tell who has an account.
func (s *Service) Register(ctx context.Context, rawEmail string) error {
	return s.sendPasswordLink(ctx, rawEmail, true)
}

// RequestPasswordReset emails a reset link if the address has an account.
// The result is the same whether or not it does.
func (s *Service) RequestPasswordReset(ctx context.Context, rawEmail string) error {
	return s.sendPasswordLink(ctx, rawEmail, false)
}

func (s *Service) sendPasswordLink(ctx context.Context, rawEmail string, create bool) error {
	email, err := newsletter.NormalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	token, err := newToken()
	if err != nil {
		return err
	}
	now := s.now().UTC()

	var user models.User
	var kind linkKind
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if create {
			// Insert-if-missing first so concurrent sign-ups lock the same row.
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "email"}}, DoNothing: true}).
				Create(&models.User{Email: email}).Error; err != nil {
				return fmt.Errorf("accounts: insert user: %w", err)
			}
		}
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("email = ?", email).Take(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("accounts: load user: %w", err)
		}
		if user.PasswordTokenSentAt != nil && now.Sub(*user.PasswordTokenSentAt) < EmailCooldown {
			return nil
		}
		ttl := ResetLinkTTL
		switch {
		case user.EmailVerifiedAt == nil:
			kind, ttl = linkSignup, SignupLinkTTL
		case create:
			kind = linkAlreadyRegistered
		default:
			kind = linkReset
		}
		return tx.Model(&user).Updates(map[string]any{
			"password_token_hash":       hashToken(token),
			"password_token_sent_at":    now,
			"password_token_expires_at": now.Add(ttl),
		}).Error
	})
	if err != nil || kind == "" {
		return err
	}

	if err := s.mail.Send(ctx, s.linkMessage(email, s.AccountURL(url.Values{"password": {token}}), kind)); err != nil {
		// Let the person try again straight away rather than wait out the cooldown.
		if clearErr := s.db.WithContext(context.WithoutCancel(ctx)).Model(&user).
			Update("password_token_sent_at", nil).Error; clearErr != nil {
			err = errors.Join(err, clearErr)
		}
		return fmt.Errorf("accounts: send %s email: %w", kind, err)
	}
	return nil
}

// SetPassword uses the token from a sign-up or reset link to set the
// account's password. It verifies the address, signs out every other
// session, and returns a new session token for this browser.
func (s *Service) SetPassword(ctx context.Context, token, password string) (string, models.User, error) {
	var user models.User
	if token == "" {
		return "", user, ErrInvalidToken
	}
	if err := checkPassword(password); err != nil {
		return "", user, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return "", user, err
	}
	sessionToken, err := newToken()
	if err != nil {
		return "", user, err
	}
	now := s.now().UTC()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("password_token_hash = ?", hashToken(token)).Take(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidToken
		}
		if err != nil {
			return fmt.Errorf("accounts: load user: %w", err)
		}
		if user.PasswordTokenExpiresAt == nil || now.After(*user.PasswordTokenExpiresAt) {
			return ErrTokenExpired
		}
		verifiedAt := now
		if user.EmailVerifiedAt != nil {
			verifiedAt = *user.EmailVerifiedAt
		}
		if err := tx.Model(&user).Updates(map[string]any{
			"password_hash":             hash,
			"email_verified_at":         verifiedAt,
			"password_token_hash":       "",
			"password_token_expires_at": nil,
		}).Error; err != nil {
			return fmt.Errorf("accounts: set password: %w", err)
		}
		// Whoever knew the old password is signed out.
		if err := tx.Where("user_id = ?", user.ID).Delete(&models.Session{}).Error; err != nil {
			return fmt.Errorf("accounts: end sessions: %w", err)
		}
		return s.createSession(tx, user.ID, sessionToken, now)
	})
	if err != nil {
		return "", user, err
	}
	return sessionToken, user, nil
}

// --- Logic: sessions ---

// Login checks an email and password and returns a new session token.
func (s *Service) Login(ctx context.Context, rawEmail, password string) (string, models.User, error) {
	var user models.User
	email, err := newsletter.NormalizeEmail(rawEmail)
	if err != nil || password == "" || len(password) > 4*MaxPasswordLength {
		return "", user, ErrInvalidCredentials
	}
	err = s.db.WithContext(ctx).Where("email = ?", email).Take(&user).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", user, fmt.Errorf("accounts: load user: %w", err)
	}
	if err != nil || user.PasswordHash == "" {
		// Spend the same time as a real check, so timing doesn't reveal accounts.
		_, _ = passwordMatches(dummyHash(), password)
		return "", models.User{}, ErrInvalidCredentials
	}
	ok, err := passwordMatches(user.PasswordHash, password)
	if err != nil {
		return "", user, err
	}
	if !ok {
		return "", models.User{}, ErrInvalidCredentials
	}
	token, err := newToken()
	if err != nil {
		return "", user, err
	}
	now := s.now().UTC()
	db := s.db.WithContext(ctx)
	if err := s.createSession(db, user.ID, token, now); err != nil {
		return "", user, err
	}
	// Housekeeping: expired sessions are dead weight.
	if err := db.Where("expires_at < ?", now).Delete(&models.Session{}).Error; err != nil {
		return "", user, fmt.Errorf("accounts: delete expired sessions: %w", err)
	}
	return token, user, nil
}

func (s *Service) createSession(db *gorm.DB, userID uint, token string, now time.Time) error {
	if err := db.Create(&models.Session{
		TokenHash: hashToken(token),
		UserID:    userID,
		ExpiresAt: now.Add(SessionTTL),
	}).Error; err != nil {
		return fmt.Errorf("accounts: create session: %w", err)
	}
	return nil
}

// Authenticate returns the account a session token belongs to.
func (s *Service) Authenticate(ctx context.Context, token string) (models.User, error) {
	var session models.Session
	if token == "" {
		return models.User{}, ErrNoSession
	}
	err := s.db.WithContext(ctx).Joins("User").
		Where("token_hash = ? AND expires_at > ?", hashToken(token), s.now().UTC()).
		Take(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && session.User == nil) {
		return models.User{}, ErrNoSession
	}
	if err != nil {
		return models.User{}, fmt.Errorf("accounts: load session: %w", err)
	}
	return *session.User, nil
}

// Logout ends one session. Ending an unknown session is not an error.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	if err := s.db.WithContext(ctx).Where("token_hash = ?", hashToken(token)).
		Delete(&models.Session{}).Error; err != nil {
		return fmt.Errorf("accounts: end session: %w", err)
	}
	return nil
}

// --- Logic: the account page ---

// Account returns what the account page shows.
func (s *Service) Account(ctx context.Context, user models.User) (models.AccountResponse, error) {
	state, err := newsletter.SubscriptionStatus(ctx, s.db, user.Email)
	if err != nil {
		return models.AccountResponse{}, err
	}
	providers, err := s.linkedProviders(ctx, user.ID)
	if err != nil {
		return models.AccountResponse{}, err
	}
	pokemon, err := s.profilePokemon(ctx, user)
	if err != nil {
		return models.AccountResponse{}, err
	}
	return models.AccountResponse{
		Email:       user.Email,
		CreatedAt:   user.CreatedAt,
		Newsletter:  state,
		HasPassword: user.PasswordHash != "",
		Providers:   providers,

		PendingEmail: user.PendingEmail,
		DisplayName:  user.DisplayName,
		Avatar:       pokemon[deref(user.AvatarSpeciesID)],
		Favorite:     pokemon[deref(user.FavoriteSpeciesID)],
	}, nil
}

// SetNewsletter subscribes or unsubscribes the account's address. The address
// is verified, so subscribing needs no confirmation email.
func (s *Service) SetNewsletter(ctx context.Context, user models.User, subscribed bool) error {
	if subscribed {
		return newsletter.SubscribeVerified(ctx, s.db, user.Email, s.now)
	}
	return newsletter.UnsubscribeEmail(ctx, s.db, user.Email)
}

// Delete removes the account after a confirmation: its password again, or its
// address typed out if it has no password. Its sessions, its sign-in
// providers, its newsletter subscription and that subscription's delivery
// records all go with it.
func (s *Service) Delete(ctx context.Context, user models.User, confirm models.DeleteAccountRequest) error {
	if user.PasswordHash == "" {
		if email, err := newsletter.NormalizeEmail(confirm.Email); err != nil || email != user.Email {
			return ErrInvalidCredentials
		}
	} else if ok, err := passwordMatches(user.PasswordHash, confirm.Password); err != nil {
		return err
	} else if !ok {
		return ErrInvalidCredentials
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", user.ID).Delete(&models.Session{}).Error; err != nil {
			return fmt.Errorf("accounts: delete sessions: %w", err)
		}
		if err := tx.Where("user_id = ?", user.ID).Delete(&models.Identity{}).Error; err != nil {
			return fmt.Errorf("accounts: delete identities: %w", err)
		}
		if err := newsletter.DeleteSubscriber(ctx, tx, user.Email); err != nil {
			return err
		}
		if err := tx.Delete(&models.User{}, user.ID).Error; err != nil {
			return fmt.Errorf("accounts: delete user: %w", err)
		}
		return nil
	})
}

// --- Helpers: tokens ---

// newToken returns 256 random bits, URL-safe.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("accounts: generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
