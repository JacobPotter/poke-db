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

// MoveSubscriber moves an account's subscription and delivery records to its
// new address. If the new address already has a subscription, the confirmed
// one is kept, or the account's own if both or neither are.
func MoveSubscriber(ctx context.Context, db *gorm.DB, from, to string) error {
	tx := db.WithContext(ctx)
	var subs []models.Subscriber
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("email IN ?", []string{from, to}).
		Find(&subs).Error; err != nil {
		return fmt.Errorf("newsletter: load subscribers: %w", err)
	}
	confirmed := map[string]bool{}
	exists := map[string]bool{}
	for _, sub := range subs {
		exists[sub.Email] = true
		confirmed[sub.Email] = sub.Status == models.SubscriberConfirmed
	}
	switch {
	case !exists[from]:
		return nil
	case confirmed[to] && !confirmed[from]:
		return DeleteSubscriber(ctx, db, from)
	case exists[to]:
		if err := DeleteSubscriber(ctx, db, to); err != nil {
			return err
		}
	}
	// Confirmation and unsubscribe links sent to the old address must not work
	// for the new one.
	unsubscribeToken, err := newToken()
	if err != nil {
		return err
	}
	if err := tx.Model(&models.Subscriber{}).Where("email = ?", from).
		Updates(map[string]any{
			"email": to, "confirm_token_hash": "", "unsubscribe_token": unsubscribeToken,
		}).Error; err != nil {
		return fmt.Errorf("newsletter: move subscriber: %w", err)
	}
	return nil
}

// ExportSubscriber returns an address's subscription and every newsletter
// email sent to it, newest first.
func ExportSubscriber(ctx context.Context, db *gorm.DB, email string) (models.ExportNewsletter, error) {
	export := models.ExportNewsletter{Deliveries: []models.ExportDelivery{}}
	state, err := SubscriptionStatus(ctx, db, email)
	if err != nil {
		return export, err
	}
	export.Status = state
	if state == models.NewsletterNone {
		return export, nil
	}
	var sub models.Subscriber
	if err := db.WithContext(ctx).Where("email = ?", email).Take(&sub).Error; err != nil {
		return export, fmt.Errorf("newsletter: load subscriber: %w", err)
	}
	export.SignedUpAt, export.ConfirmedAt = &sub.CreatedAt, sub.ConfirmedAt
	err = db.WithContext(ctx).Table("newsletter_deliveries AS d").
		Select("to_char(i.week_start, 'YYYY-MM-DD') AS week_start, i.subject, d.sent_at").
		Joins("JOIN newsletter_issues AS i ON i.id = d.issue_id").
		Where("d.subscriber_id = ?", sub.ID).Order("i.week_start DESC").Scan(&export.Deliveries).Error
	if err != nil {
		return export, fmt.Errorf("newsletter: load deliveries: %w", err)
	}
	return export, nil
}
