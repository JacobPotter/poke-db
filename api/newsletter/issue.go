package newsletter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	pokemail "github.com/JacobPotter/poke-db/api/mail"
	"github.com/JacobPotter/poke-db/api/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// --- Config: batch size and stored issue shape ---

// sendBatch is how many subscribers are loaded at a time.
const sendBatch = 500

// IssueContent is what an issue stores: the facts and the model's write-up.
type IssueContent struct {
	Facts   Facts   `json:"facts"`
	Writeup Writeup `json:"writeup"`
}

// --- Logic: build and save the week's issue ---

// BuildIssue picks a Pokémon and writes the issue for the week starting
// weekStart, without saving it.
func (s *Service) BuildIssue(ctx context.Context, weekStart time.Time, w Writer) (*models.NewsletterIssue, error) {
	speciesID, err := pickSpecies(ctx, s.db)
	if err != nil {
		return nil, err
	}
	facts, err := s.loadFacts(ctx, speciesID)
	if err != nil {
		return nil, err
	}
	writeup, err := write(ctx, w, facts)
	if err != nil {
		return nil, err
	}
	content, err := json.Marshal(IssueContent{Facts: facts, Writeup: writeup})
	if err != nil {
		return nil, fmt.Errorf("newsletter: encode issue: %w", err)
	}
	issue := &models.NewsletterIssue{
		WeekStart:        WeekStart(weekStart),
		PokemonSpeciesID: speciesID,
		Subject:          fmt.Sprintf("Pokémon of the Week: %s, the %s", facts.Name, facts.Genus),
		Content:          content,
	}
	if named, ok := w.(interface{ Name() string }); ok {
		issue.Model = named.Name()
	}
	return issue, nil
}

// EnsureIssue returns the saved issue for weekStart's week, building and
// saving one first if there is none. The model is only called once per week.
func (s *Service) EnsureIssue(ctx context.Context, weekStart time.Time, w Writer) (*models.NewsletterIssue, error) {
	week := WeekStart(weekStart)
	issue, err := s.issueForWeek(ctx, week)
	if err != nil || issue != nil {
		return issue, err
	}
	built, err := s.BuildIssue(ctx, week, w)
	if err != nil {
		return nil, err
	}
	// Another run may have saved the week's issue meanwhile; keep theirs.
	if err := s.db.WithContext(ctx).
		Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "week_start"}}, DoNothing: true}).
		Create(built).Error; err != nil {
		return nil, fmt.Errorf("newsletter: save issue: %w", err)
	}
	return s.issueForWeek(ctx, week)
}

func (s *Service) issueForWeek(ctx context.Context, week time.Time) (*models.NewsletterIssue, error) {
	var issue models.NewsletterIssue
	err := s.db.WithContext(ctx).Where("week_start = ?", week.Format(time.DateOnly)).Take(&issue).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("newsletter: load issue: %w", err)
	}
	return &issue, nil
}

// --- Output: render one recipient's email ---

// RenderIssue builds the email for one recipient. unsubscribeToken may be
// empty for a test send, in which case the footer links to the sign-up page.
func (s *Service) RenderIssue(issue *models.NewsletterIssue, to, unsubscribeToken string) (pokemail.Message, error) {
	var content IssueContent
	if err := json.Unmarshal(issue.Content, &content); err != nil {
		return pokemail.Message{}, fmt.Errorf("newsletter: decode issue %d: %w", issue.ID, err)
	}
	// A test send has no subscriber, so its footer links to the sign-up page.
	unsubscribeURL := s.baseURL.JoinPath("newsletter").String()
	var headers map[string]string
	if unsubscribeToken != "" {
		unsubscribeURL = s.PageURL("unsubscribe", unsubscribeToken)
		headers = s.UnsubscribeHeaders(unsubscribeToken)
	}
	text, html, err := renderIssue(issueView{
		Facts:          content.Facts,
		Writeup:        content.Writeup,
		Week:           issue.WeekStart.Format("January 2, 2006"),
		UnsubscribeURL: unsubscribeURL,
		HomeURL:        s.baseURL.String(),
	})
	if err != nil {
		return pokemail.Message{}, err
	}
	return pokemail.Message{
		To:      to,
		Subject: issue.Subject,
		Text:    text,
		HTML:    html,
		Headers: headers,
		Bulk:    true,
	}, nil
}

// --- Logic: send to subscribers ---

// SendReport counts one run of SendIssue.
type SendReport struct {
	Sent   int
	Failed int
}

// SendIssue emails the issue to every confirmed subscriber who hasn't had it
// yet, waiting pace between sends. A failed recipient doesn't stop the run;
// their error is returned at the end and a re-run retries only them.
func (s *Service) SendIssue(ctx context.Context, issue *models.NewsletterIssue, pace time.Duration) (SendReport, error) {
	var report SendReport
	var errs []error
	var lastID uint
	first := true
	for {
		var batch []models.Subscriber
		err := s.db.WithContext(ctx).
			Where("status = ? AND id > ?", models.SubscriberConfirmed, lastID).
			Where("NOT EXISTS (SELECT 1 FROM newsletter_deliveries d WHERE d.issue_id = ? AND d.subscriber_id = subscribers.id)", issue.ID).
			Order("id").Limit(sendBatch).Find(&batch).Error
		if err != nil {
			return report, errors.Join(append(errs, fmt.Errorf("newsletter: load subscribers: %w", err))...)
		}
		for _, sub := range batch {
			lastID = sub.ID
			if !first {
				if err := sleep(ctx, pace); err != nil {
					return report, errors.Join(append(errs, err)...)
				}
			}
			first = false
			if err := s.sendTo(ctx, issue, sub); err != nil {
				report.Failed++
				// The subscriber ID, not the address, keeps logs free of personal data.
				errs = append(errs, fmt.Errorf("subscriber %d: %w", sub.ID, err))
				slog.WarnContext(ctx, "newsletter send failed", "subscriber_id", sub.ID, "error", err)
				continue
			}
			report.Sent++
		}
		if len(batch) < sendBatch {
			return report, errors.Join(errs...)
		}
	}
}

func (s *Service) sendTo(ctx context.Context, issue *models.NewsletterIssue, sub models.Subscriber) error {
	msg, err := s.RenderIssue(issue, sub.Email, sub.UnsubscribeToken)
	if err != nil {
		return err
	}
	if err := s.mail.Send(ctx, msg); err != nil {
		return err
	}

	// --- Observability: a failed delivery record is logged, not returned ---
	// The mail server has it now; a failure to record it would only cause a
	// duplicate on a re-run, so don't count it as a failed send.
	delivery := models.NewsletterDelivery{IssueID: issue.ID, SubscriberID: sub.ID, SentAt: s.now().UTC()}
	if err := s.db.WithContext(context.WithoutCancel(ctx)).
		Clauses(clause.OnConflict{DoNothing: true}).Create(&delivery).Error; err != nil {
		slog.ErrorContext(ctx, "newsletter delivery not recorded; a re-run may send a duplicate",
			"subscriber_id", sub.ID, "issue_id", issue.ID, "error", err)
	}
	return nil
}

// SendTest emails the issue to one address without recording a delivery.
func (s *Service) SendTest(ctx context.Context, issue *models.NewsletterIssue, to string) error {
	email, err := NormalizeEmail(to)
	if err != nil {
		return err
	}
	msg, err := s.RenderIssue(issue, email, "")
	if err != nil {
		return err
	}
	return s.mail.Send(ctx, msg)
}

// --- Helpers: cancellable wait ---

// sleep waits for d, or returns early with ctx's cause when ctx is cancelled.
// The standard library has no cancellable sleep; time.Sleep ignores ctx.
func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-t.C:
		return nil
	}
}
