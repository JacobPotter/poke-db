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

// NewsletterIssue is one week's Pokémon of the Week. It is saved before any
// email goes out, so a re-run for the same week resends the same issue.
type NewsletterIssue struct {
	ID uint `gorm:"primaryKey"`
	// WeekStart is the Monday (UTC) that starts the issue's week.
	WeekStart        time.Time `gorm:"type:date;uniqueIndex;not null"`
	PokemonSpeciesID uint      `gorm:"index;not null"`
	Subject          string    `gorm:"not null"`
	// Model is the provider and model that wrote the prose, e.g.
	// "anthropic/claude-haiku-5-5".
	Model string
	// Content is the facts and the model's write-up as JSON; each email is
	// rendered from it with the subscriber's own unsubscribe link.
	Content   []byte `gorm:"type:jsonb;not null"`
	CreatedAt time.Time
}

// NewsletterDelivery records that an issue reached a subscriber's mail server.
type NewsletterDelivery struct {
	IssueID      uint `gorm:"primaryKey;autoIncrement:false"`
	SubscriberID uint `gorm:"primaryKey;autoIncrement:false;index"`
	SentAt       time.Time
}
