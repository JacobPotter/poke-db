package models

import "time"

// SubscriberStatus is where a newsletter subscriber is in double opt-in.
type SubscriberStatus string

const (
	// SubscriberPending has signed up but not clicked the confirmation link.
	SubscriberPending SubscriberStatus = "pending"
	// SubscriberConfirmed receives the weekly email.
	SubscriberConfirmed SubscriberStatus = "confirmed"
	// SubscriberUnsubscribed opted out; signing up again restarts opt-in.
	SubscriberUnsubscribed SubscriberStatus = "unsubscribed"
)

// Subscriber is one email address signed up for the weekly newsletter.
type Subscriber struct {
	ID     uint             `gorm:"primaryKey"`
	Email  string           `gorm:"uniqueIndex;not null"`
	Status SubscriberStatus `gorm:"not null;default:pending;index"`
	// ConfirmTokenHash is the SHA-256 of the latest confirmation token; the
	// token itself only exists in the email.
	ConfirmTokenHash string `gorm:"index"`
	ConfirmSentAt    *time.Time
	ConfirmedAt      *time.Time
	// UnsubscribeToken goes in every email, so it is stored as is.
	UnsubscribeToken string `gorm:"uniqueIndex;not null"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// SubscribeRequest is the body of POST /newsletter/subscribe.
type SubscribeRequest struct {
	Email string `json:"email" example:"ash@example.com"`
}

// NewsletterTokenRequest is the body of POST /newsletter/confirm and
// /newsletter/unsubscribe.
type NewsletterTokenRequest struct {
	Token string `json:"token"`
}

// MessageResponse is a short human-readable result.
type MessageResponse struct {
	Message string `json:"message"`
}
