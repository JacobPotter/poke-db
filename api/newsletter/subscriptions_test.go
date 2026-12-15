package newsletter

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	pokemail "github.com/JacobPotter/poke-db/api/mail"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNormalizeEmail(t *testing.T) {
	for in, want := range map[string]string{
		"Ash@Example.COM":       "ash@example.com",
		"  misty@cerulean.gym ": "misty@cerulean.gym",
		"brock+rock@pewter.org": "brock+rock@pewter.org",
	} {
		got, err := NormalizeEmail(in)
		require.NoError(t, err, in)
		require.Equal(t, want, got)
	}
	for _, in := range []string{
		"", "ash", "ash@localhost", "Ash <ash@example.com>", "ash@example.com, gary@example.com",
		"ash@example.com (trainer)", strings.Repeat("a", 250) + "@example.com",
	} {
		_, err := NormalizeEmail(in)
		require.ErrorIs(t, err, ErrInvalidEmail, in)
	}
}

// newTestService connects to the test database and returns a service whose
// clock the test controls.
func newTestService(t *testing.T) (*Service, *pokemail.MemorySender, *time.Time) {
	t.Helper()
	models.ConnectDatabase()
	sender := &pokemail.MemorySender{}
	svc, err := NewService(models.DB, sender, "https://poke.example.com/")
	require.NoError(t, err)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	return svc, sender, &now
}

// uniqueEmail returns an address no other test uses, removed after the test.
func uniqueEmail(t *testing.T) string {
	t.Helper()
	email := "trainer-" + uuid.NewString() + "@example.com"
	t.Cleanup(func() { models.DB.Where("email = ?", email).Delete(&models.Subscriber{}) })
	return email
}

var confirmLink = regexp.MustCompile(`https://poke\.example\.com/newsletter\?confirm=([A-Za-z0-9_-]+)`)

// confirmToken pulls the token out of the last confirmation email.
func confirmToken(t *testing.T, sender *pokemail.MemorySender) string {
	t.Helper()
	sent := sender.Sent()
	require.NotEmpty(t, sent)
	match := confirmLink.FindStringSubmatch(sent[len(sent)-1].Text)
	require.NotNil(t, match, "confirmation email has no link")
	require.Contains(t, sent[len(sent)-1].HTML, match[0])
	return match[1]
}

func subscriber(t *testing.T, email string) models.Subscriber {
	t.Helper()
	var sub models.Subscriber
	require.NoError(t, models.DB.Where("email = ?", email).Take(&sub).Error)
	return sub
}

func TestDoubleOptInFlow(t *testing.T) {
	svc, sender, now := newTestService(t)
	email := uniqueEmail(t)

	require.NoError(t, svc.Subscribe(t.Context(), strings.ToUpper(email)))
	sent := sender.Sent()
	require.Len(t, sent, 1)
	require.Equal(t, email, sent[0].To)
	require.Equal(t, confirmationSubject, sent[0].Subject)
	sub := subscriber(t, email)
	require.Equal(t, models.SubscriberPending, sub.Status)
	token := confirmToken(t, sender)
	require.NotEqual(t, token, sub.ConfirmTokenHash, "only the hash is stored")

	*now = now.Add(time.Hour)
	require.NoError(t, svc.Confirm(t.Context(), token))
	sub = subscriber(t, email)
	require.Equal(t, models.SubscriberConfirmed, sub.Status)
	require.NotNil(t, sub.ConfirmedAt)
	require.NoError(t, svc.Confirm(t.Context(), token), "confirming twice is fine")

	// Signing up again while confirmed sends nothing and changes nothing.
	*now = now.Add(time.Hour)
	require.NoError(t, svc.Subscribe(t.Context(), email))
	require.Len(t, sender.Sent(), 1)
	require.Equal(t, models.SubscriberConfirmed, subscriber(t, email).Status)

	require.NoError(t, svc.Unsubscribe(t.Context(), sub.UnsubscribeToken))
	require.Equal(t, models.SubscriberUnsubscribed, subscriber(t, email).Status)
	require.NoError(t, svc.Unsubscribe(t.Context(), sub.UnsubscribeToken), "unsubscribing twice is fine")
	require.ErrorIs(t, svc.Confirm(t.Context(), token), ErrInvalidToken, "an old link must not resubscribe")

	// Signing up again restarts opt-in with a new link.
	require.NoError(t, svc.Subscribe(t.Context(), email))
	require.Len(t, sender.Sent(), 2)
	require.Equal(t, models.SubscriberPending, subscriber(t, email).Status)
	require.NoError(t, svc.Confirm(t.Context(), confirmToken(t, sender)))
	require.Equal(t, sub.UnsubscribeToken, subscriber(t, email).UnsubscribeToken, "the unsubscribe token is stable")
}

func TestSubscribeCooldownAndNewLink(t *testing.T) {
	svc, sender, now := newTestService(t)
	email := uniqueEmail(t)

	require.NoError(t, svc.Subscribe(t.Context(), email))
	first := confirmToken(t, sender)
	*now = now.Add(ResendCooldown - time.Second)
	require.NoError(t, svc.Subscribe(t.Context(), email))
	require.Len(t, sender.Sent(), 1, "no second email inside the cooldown")

	*now = now.Add(2 * time.Second)
	require.NoError(t, svc.Subscribe(t.Context(), email))
	require.Len(t, sender.Sent(), 2)
	second := confirmToken(t, sender)
	require.NotEqual(t, first, second)
	require.ErrorIs(t, svc.Confirm(t.Context(), first), ErrInvalidToken, "a new link replaces the old one")
	require.NoError(t, svc.Confirm(t.Context(), second))
}

func TestConfirmExpires(t *testing.T) {
	svc, sender, now := newTestService(t)
	email := uniqueEmail(t)
	require.NoError(t, svc.Subscribe(t.Context(), email))
	*now = now.Add(ConfirmTTL + time.Minute)
	require.ErrorIs(t, svc.Confirm(t.Context(), confirmToken(t, sender)), ErrTokenExpired)
	require.Equal(t, models.SubscriberPending, subscriber(t, email).Status)
}

func TestSubscribeSendFailureAllowsRetry(t *testing.T) {
	svc, sender, _ := newTestService(t)
	email := uniqueEmail(t)
	sender.Err = errors.New("smtp: connecting or signing in: timed out")
	require.ErrorContains(t, svc.Subscribe(t.Context(), email), "timed out")
	require.Nil(t, subscriber(t, email).ConfirmSentAt)

	sender.Err = nil
	require.NoError(t, svc.Subscribe(t.Context(), email), "no cooldown after a failed send")
	require.Len(t, sender.Sent(), 1)
}

func TestInvalidTokens(t *testing.T) {
	svc, _, _ := newTestService(t)
	for _, token := range []string{"", "not-a-real-token"} {
		require.ErrorIs(t, svc.Confirm(t.Context(), token), ErrInvalidToken)
		require.ErrorIs(t, svc.Unsubscribe(t.Context(), token), ErrInvalidToken)
	}
	require.ErrorIs(t, svc.Subscribe(t.Context(), "Ash <ash@example.com>"), ErrInvalidEmail)
}

func TestLinks(t *testing.T) {
	svc, _, _ := newTestService(t)
	require.Equal(t, "https://poke.example.com/newsletter?unsubscribe=a%2Bb", svc.PageURL("unsubscribe", "a+b"))
	headers := svc.UnsubscribeHeaders("tok")
	require.Equal(t, "<https://poke.example.com/api/v1/newsletter/unsubscribe?token=tok>", headers["List-Unsubscribe"])
	require.Equal(t, "List-Unsubscribe=One-Click", headers["List-Unsubscribe-Post"])

	for _, bad := range []string{"", "poke.example.com", "ftp://poke.example.com", "https://"} {
		_, err := NewService(models.DB, &pokemail.MemorySender{}, bad)
		require.Error(t, err, bad)
	}
	sub, err := NewService(models.DB, &pokemail.MemorySender{}, "https://example.com/pokedb/")
	require.NoError(t, err)
	link, err := url.Parse(sub.PageURL("confirm", "x"))
	require.NoError(t, err)
	require.Equal(t, "/pokedb/newsletter", link.Path, "a base path is kept")
}
