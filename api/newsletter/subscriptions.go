// Package newsletter runs the weekly "Pokémon of the week" email: double
// opt-in subscriptions, and (in the cmd/newsletter job) picking, writing and
// sending each issue.
package newsletter

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"time"

	pokemail "github.com/JacobPotter/poke-db/api/mail"
	"github.com/JacobPotter/poke-db/api/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// --- Config: link lifetimes, limits and errors ---

const (
	// ConfirmTTL is how long a confirmation link works.
	ConfirmTTL = 48 * time.Hour
	// ResendCooldown stops repeated sign-ups from mailing an address more than
	// once in this window.
	ResendCooldown = 10 * time.Minute
	// maxEmailLength is the longest address SMTP allows in a path (RFC 5321).
	maxEmailLength = 254
)

var (
	// ErrInvalidEmail means the address isn't one bare email address.
	ErrInvalidEmail = errors.New("newsletter: invalid email address")
	// ErrInvalidToken means no subscriber has this token, or it no longer applies.
	ErrInvalidToken = errors.New("newsletter: invalid or already used link")
	// ErrTokenExpired means the confirmation link is older than ConfirmTTL.
	ErrTokenExpired = errors.New("newsletter: confirmation link expired")
)

// --- Wiring: the service and its dependencies ---

// Service manages subscriptions. Construct it with NewService.
type Service struct {
	db      *gorm.DB
	mail    pokemail.Sender
	baseURL *url.URL
	now     func() time.Time
}

// NewService returns a Service. baseURL is the public site address that
// links in emails point to, such as https://poke.example.com.
func NewService(db *gorm.DB, sender pokemail.Sender, baseURL string) (*Service, error) {
	if db == nil || sender == nil {
		return nil, errors.New("newsletter: database and mail sender are required")
	}
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("newsletter: NEWSLETTER_BASE_URL must be an absolute http(s) URL")
	}
	return &Service{db: db, mail: sender, baseURL: u, now: time.Now}, nil
}

// --- Logic: double opt-in ---

// NormalizeEmail returns the lowercased address, or ErrInvalidEmail unless the
// input is exactly one bare address (no display name or comments).
func NormalizeEmail(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxEmailLength {
		return "", ErrInvalidEmail
	}
	addr, err := mail.ParseAddress(raw)
	if err != nil || addr.Name != "" || addr.Address != raw {
		return "", ErrInvalidEmail
	}
	at := strings.LastIndexByte(raw, '@')
	if at < 1 || !strings.Contains(raw[at+1:], ".") {
		return "", ErrInvalidEmail
	}
	return strings.ToLower(raw), nil
}

// Subscribe starts double opt-in for an address and emails it a confirmation
// link. Confirmed addresses and addresses mailed within ResendCooldown are
// left alone, so callers can't tell from the result who is subscribed.
func (s *Service) Subscribe(ctx context.Context, rawEmail string) error {
	email, err := NormalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	unsubscribeToken, err := newToken()
	if err != nil {
		return err
	}
	confirmToken, err := newToken()
	if err != nil {
		return err
	}
	now := s.now().UTC()

	var sub models.Subscriber
	send := false
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Insert-if-missing first so two concurrent sign-ups for a new address
		// both end up locking the same row instead of racing on the unique index.
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "email"}}, DoNothing: true}).
			Create(&models.Subscriber{
				Email:            email,
				Status:           models.SubscriberPending,
				UnsubscribeToken: unsubscribeToken,
			}).Error; err != nil {
			return fmt.Errorf("newsletter: insert subscriber: %w", err)
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("email = ?", email).Take(&sub).Error; err != nil {
			return fmt.Errorf("newsletter: load subscriber: %w", err)
		}
		if sub.Status == models.SubscriberConfirmed {
			return nil
		}
		if sub.Status == models.SubscriberPending && sub.ConfirmSentAt != nil && now.Sub(*sub.ConfirmSentAt) < ResendCooldown {
			return nil
		}
		send = true
		return tx.Model(&sub).Updates(map[string]any{
			"status":             models.SubscriberPending,
			"confirm_token_hash": hashToken(confirmToken),
			"confirm_sent_at":    now,
		}).Error
	})
	if err != nil || !send {
		return err
	}

	if err := s.mail.Send(ctx, s.confirmationMessage(email, confirmToken)); err != nil {
		// Let the person try again straight away rather than wait out the cooldown.
		if clearErr := s.db.WithContext(context.WithoutCancel(ctx)).Model(&sub).
			Update("confirm_sent_at", nil).Error; clearErr != nil {
			err = errors.Join(err, clearErr)
		}
		return fmt.Errorf("newsletter: send confirmation: %w", err)
	}
	return nil
}

// Confirm completes double opt-in. Confirming twice is not an error.
func (s *Service) Confirm(ctx context.Context, token string) error {
	if token == "" {
		return ErrInvalidToken
	}
	now := s.now().UTC()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var sub models.Subscriber
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("confirm_token_hash = ?", hashToken(token)).Take(&sub).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidToken
		}
		if err != nil {
			return fmt.Errorf("newsletter: load subscriber: %w", err)
		}
		switch sub.Status {
		case models.SubscriberConfirmed:
			return nil
		case models.SubscriberUnsubscribed:
			// An old link must not undo an unsubscribe.
			return ErrInvalidToken
		}
		if sub.ConfirmSentAt == nil || now.Sub(*sub.ConfirmSentAt) > ConfirmTTL {
			return ErrTokenExpired
		}
		return tx.Model(&sub).Updates(map[string]any{
			"status":       models.SubscriberConfirmed,
			"confirmed_at": now,
		}).Error
	})
}

// Unsubscribe stops all email to the token's subscriber. Unsubscribing twice
// is not an error.
func (s *Service) Unsubscribe(ctx context.Context, token string) error {
	if token == "" {
		return ErrInvalidToken
	}
	result := s.db.WithContext(ctx).Model(&models.Subscriber{}).
		Where("unsubscribe_token = ?", token).
		Update("status", models.SubscriberUnsubscribed)
	if result.Error != nil {
		return fmt.Errorf("newsletter: unsubscribe: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrInvalidToken
	}
	return nil
}

// --- Output: links and unsubscribe headers ---

// PageURL returns the newsletter page on the public site with one query value.
func (s *Service) PageURL(key, value string) string {
	u := *s.baseURL
	u.Path += "/newsletter"
	u.RawQuery = url.Values{key: {value}}.Encode()
	return u.String()
}

// UnsubscribeHeaders are the RFC 2369 and RFC 8058 headers that let mail
// apps offer one-click unsubscribe.
func (s *Service) UnsubscribeHeaders(token string) map[string]string {
	u := *s.baseURL
	u.Path += "/api/v1/newsletter/unsubscribe"
	u.RawQuery = url.Values{"token": {token}}.Encode()
	return map[string]string{
		"List-Unsubscribe":      "<" + u.String() + ">",
		"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
	}
}

// --- Helpers: tokens ---

// newToken returns 256 random bits, URL-safe.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("newsletter: generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
