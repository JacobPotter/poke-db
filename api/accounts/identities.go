package accounts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/newsletter"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// --- Logic: signing in with a provider ---

// FinishOAuth completes a sign-in from the provider's callback and returns a
// new session token. The caller has already checked the callback's state
// against flow.
//
// A provider identity seen before signs in to its account. A new one joins
// the account with its verified address, which is created if there is none.
func (s *Service) FinishOAuth(ctx context.Context, flow OAuthFlow, code string) (string, models.User, error) {
	p, err := s.provider(flow.Provider)
	if err != nil {
		return "", models.User{}, err
	}
	identity, err := s.fetchIdentity(ctx, p, code, flow.Verifier)
	if err != nil {
		return "", models.User{}, err
	}
	token, err := newToken()
	if err != nil {
		return "", models.User{}, err
	}
	now := s.now().UTC()
	var user models.User
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		user, err = identityUser(tx, p.Name, identity.subject)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			user, err = linkIdentity(tx, p.Name, identity, now)
		}
		if err != nil {
			return err
		}
		return s.createSession(tx, user.ID, token, now)
	})
	if err != nil {
		return "", models.User{}, err
	}
	return token, user, nil
}

// identityUser returns the account a provider identity belongs to, or
// gorm.ErrRecordNotFound.
func identityUser(tx *gorm.DB, provider, subject string) (models.User, error) {
	var user models.User
	err := tx.Where("id = (?)", tx.Model(&models.Identity{}).Select("user_id").
		Where("provider = ? AND subject = ?", provider, subject)).Take(&user).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		err = fmt.Errorf("accounts: load identity: %w", err)
	}
	return user, err
}

// linkIdentity adds a new provider identity to the account with its verified
// address, creating the account if needed. The provider has proved the
// address, so this also finishes a sign-up whose emailed link wasn't used.
func linkIdentity(tx *gorm.DB, provider string, identity providerIdentity, now time.Time) (models.User, error) {
	var user models.User
	if identity.email == "" {
		return user, ErrUnverifiedEmail
	}
	email, err := newsletter.NormalizeEmail(identity.email)
	if err != nil {
		return user, ErrUnverifiedEmail
	}
	// Insert-if-missing first so concurrent sign-ins lock the same row.
	if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "email"}}, DoNothing: true}).
		Create(&models.User{Email: email, EmailVerifiedAt: &now}).Error; err != nil {
		return user, fmt.Errorf("accounts: insert user: %w", err)
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("email = ?", email).Take(&user).Error; err != nil {
		return user, fmt.Errorf("accounts: load user: %w", err)
	}
	if user.EmailVerifiedAt == nil {
		if err := tx.Model(&user).Update("email_verified_at", now).Error; err != nil {
			return user, fmt.Errorf("accounts: verify address: %w", err)
		}
	}
	// A double-clicked callback may have just added the same identity.
	if err := tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "provider"}, {Name: "subject"}}, DoNothing: true,
	}).Create(&models.Identity{
		UserID: user.ID, Provider: provider, Subject: identity.subject, Email: email,
	}).Error; err != nil {
		return user, fmt.Errorf("accounts: insert identity: %w", err)
	}
	return user, nil
}

// linkedProviders returns the providers that can sign in to an account.
func (s *Service) linkedProviders(ctx context.Context, userID uint) ([]string, error) {
	providers := []string{}
	err := s.db.WithContext(ctx).Model(&models.Identity{}).Where("user_id = ?", userID).
		Distinct().Order("provider").Pluck("provider", &providers).Error
	if err != nil {
		return nil, fmt.Errorf("accounts: load identities: %w", err)
	}
	return providers, nil
}
