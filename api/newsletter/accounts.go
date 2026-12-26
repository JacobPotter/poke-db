package newsletter

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/JacobPotter/poke-db/api/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// --- Logic: subscriptions owned by verified accounts ---
//
// An account owns the subscriber row with its email address. The account's
// address is already verified, so these skip double opt-in and send no email.

// SubscriptionStatus returns the newsletter state of a verified address.
func SubscriptionStatus(ctx context.Context, db *gorm.DB, email string) (models.NewsletterState, error) {
	var sub models.Subscriber
	err := db.WithContext(ctx).Select("status").Where("email = ?", email).Take(&sub).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.NewsletterNone, nil
	}
	if err != nil {
		return "", fmt.Errorf("newsletter: load subscriber: %w", err)
	}
	switch sub.Status {
	case models.SubscriberConfirmed:
		return models.NewsletterSubscribed, nil
	case models.SubscriberUnsubscribed:
		return models.NewsletterUnsubscribed, nil
	default:
		return models.NewsletterPending, nil
	}
}

// SubscribeVerified subscribes a verified address straight away, adopting any
// existing subscriber row for it.
func SubscribeVerified(ctx context.Context, db *gorm.DB, email string, now func() time.Time) error {
	unsubscribeToken, err := newToken()
	if err != nil {
		return err
	}
	at := now().UTC()
	err = db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "email"}},
		DoUpdates: clause.Assignments(map[string]any{
			"status":             models.SubscriberConfirmed,
			"confirmed_at":       gorm.Expr("COALESCE(subscribers.confirmed_at, ?)", at),
			"confirm_token_hash": "",
			"updated_at":         at,
		}),
	}).Create(&models.Subscriber{
		Email:            email,
		Status:           models.SubscriberConfirmed,
		ConfirmedAt:      &at,
		UnsubscribeToken: unsubscribeToken,
	}).Error
	if err != nil {
		return fmt.Errorf("newsletter: subscribe verified address: %w", err)
	}
	return nil
}

// UnsubscribeEmail stops the weekly email to an address. It is not an error
// if the address never subscribed.
func UnsubscribeEmail(ctx context.Context, db *gorm.DB, email string) error {
	err := db.WithContext(ctx).Model(&models.Subscriber{}).Where("email = ?", email).
		Update("status", models.SubscriberUnsubscribed).Error
	if err != nil {
		return fmt.Errorf("newsletter: unsubscribe address: %w", err)
	}
	return nil
}

// DeleteSubscriber removes an address's subscriber row and its delivery
// records. Pass a transaction to delete them along with an account.
func DeleteSubscriber(ctx context.Context, db *gorm.DB, email string) error {
	tx := db.WithContext(ctx)
	ids := tx.Model(&models.Subscriber{}).Select("id").Where("email = ?", email)
	if err := tx.Where("subscriber_id IN (?)", ids).Delete(&models.NewsletterDelivery{}).Error; err != nil {
		return fmt.Errorf("newsletter: delete deliveries: %w", err)
	}
	if err := tx.Where("email = ?", email).Delete(&models.Subscriber{}).Error; err != nil {
		return fmt.Errorf("newsletter: delete subscriber: %w", err)
	}
	return nil
}
