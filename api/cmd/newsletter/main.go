// Command newsletter sends the weekly Pokémon of the Week email. A Kubernetes
// CronJob runs it once a week; re-running it in the same week is safe.
//
//	newsletter send-weekly                 pick, write and save this week's issue, then email every
//	                                       confirmed subscriber who hasn't had it yet
//	newsletter send-weekly -to a@b.com     email this week's issue (saving it if new) to one address only
//	newsletter send-weekly -dry-run        write a fresh issue and print it; saves and sends nothing
//
// Flags: -week YYYY-MM-DD picks the week (default: this week, Monday UTC),
// -pace sets the wait between emails, and -html FILE also writes the
// rendered HTML to FILE.
//
// Settings: DB_*; the model (LLM_PROVIDER = ollama with OLLAMA_URL, anthropic
// with ANTHROPIC_API_KEY, or gemini with GEMINI_API_KEY, plus optional
// LLM_MODEL and LLM_TIMEOUT); SMTP_* and MAIL_FROM (not needed with -dry-run);
// and NEWSLETTER_BASE_URL.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JacobPotter/poke-db/api/llm"
	"github.com/JacobPotter/poke-db/api/mail"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/newsletter"
	"github.com/JacobPotter/poke-db/api/telemetry"
	"github.com/joho/godotenv"
)

// --- Config: command-line usage and options ---

const usage = `usage: newsletter send-weekly [-week YYYY-MM-DD] [-dry-run | -to ADDRESS] [-pace 1s] [-html FILE]`

type options struct {
	week     time.Time
	dryRun   bool
	to       string
	pace     time.Duration
	htmlPath string
}

// --- Setup: logging, .env, signals, telemetry, exit codes ---

func main() {
	telemetry.SetupLogging(os.Stdout)
	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err := godotenv.Load(); err != nil {
		slog.Debug("no .env file loaded")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownTelemetry, err := telemetry.Setup(ctx, os.Getenv)
	if err != nil {
		slog.Error("telemetry setup failed", "error", err)
		os.Exit(1)
	}
	err = run(ctx, opts)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	telemetry.Shutdown(shutdownCtx, shutdownTelemetry)
	cancel()
	if err != nil {
		slog.Error("newsletter failed", "error", err)
		os.Exit(1)
	}
}

// --- Config: parse and validate flags ---

func parseArgs(args []string) (options, error) {
	if len(args) == 0 || args[0] != "send-weekly" {
		return options{}, errors.New("newsletter: unknown command")
	}
	var opts options
	var week string
	flags := flag.NewFlagSet("send-weekly", flag.ContinueOnError)
	flags.StringVar(&week, "week", "", "any date in the issue's week, YYYY-MM-DD (default: today, UTC)")
	flags.BoolVar(&opts.dryRun, "dry-run", false, "write a fresh issue and print it; save and send nothing")
	flags.StringVar(&opts.to, "to", "", "send the issue only to this address and record no delivery")
	flags.DurationVar(&opts.pace, "pace", time.Second, "wait between emails")
	flags.StringVar(&opts.htmlPath, "html", "", "also write the rendered HTML email to this file")
	if err := flags.Parse(args[1:]); err != nil {
		return options{}, err
	}
	if flags.NArg() != 0 {
		return options{}, errors.New("newsletter: unexpected arguments")
	}
	if opts.dryRun && opts.to != "" {
		return options{}, errors.New("newsletter: -dry-run and -to can't be combined")
	}
	opts.week = time.Now()
	if week != "" {
		t, err := time.Parse(time.DateOnly, week)
		if err != nil {
			return options{}, errors.New("newsletter: -week must look like 2026-12-14")
		}
		opts.week = t
	}
	return opts, nil
}

func run(ctx context.Context, opts options) error {
	// --- Wiring: database, mail sender, service and LLM client from env ---
	models.ConnectDatabase()

	var sender mail.Sender = &mail.MemorySender{}
	if !opts.dryRun {
		cfg, err := mail.ConfigFromEnv(os.Getenv)
		if err != nil {
			return err
		}
		if cfg == nil {
			return errors.New("SMTP_HOST is not set")
		}
		if sender, err = mail.NewSMTPSender(*cfg); err != nil {
			return err
		}
	}
	svc, err := newsletter.NewService(models.DB, sender, os.Getenv("NEWSLETTER_BASE_URL"))
	if err != nil {
		return err
	}
	provider, err := llm.FromEnv(os.Getenv)
	if err != nil {
		return err
	}
	var w newsletter.Writer = missingWriter{}
	if provider != nil {
		w = provider
		slog.InfoContext(ctx, "using model", "model", provider.Name())
	}

	if opts.dryRun {
		issue, err := svc.BuildIssue(ctx, opts.week, w)
		if err != nil {
			return err
		}
		return preview(svc, issue, opts.htmlPath)
	}

	// --- Logic: save this week's issue, then test-send it or send it to everyone ---
	issue, err := svc.EnsureIssue(ctx, opts.week, w)
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "issue ready", "issue_id", issue.ID, "week", issue.WeekStart.Format(time.DateOnly),
		"species_id", issue.PokemonSpeciesID, "subject", issue.Subject, "written_by", issue.Model)
	if opts.htmlPath != "" {
		if err := writeHTML(svc, issue, opts.htmlPath); err != nil {
			return err
		}
	}

	if opts.to != "" {
		if err := svc.SendTest(ctx, issue, opts.to); err != nil {
			return err
		}
		slog.InfoContext(ctx, "test email sent")
		return nil
	}

	started := time.Now()
	report, err := svc.SendIssue(ctx, issue, opts.pace)
	slog.InfoContext(ctx, "issue sent", "issue_id", issue.ID, "sent", report.Sent, "failed", report.Failed,
		"duration", time.Since(started).Round(time.Millisecond).String())
	return err
}

// --- Output: print the preview and write the HTML file ---

// preview prints an unsaved issue to stdout.
func preview(svc *newsletter.Service, issue *models.NewsletterIssue, htmlPath string) error {
	msg, err := svc.RenderIssue(issue, "preview@example.com", "")
	if err != nil {
		return err
	}
	var content newsletter.IssueContent
	if err := json.Unmarshal(issue.Content, &content); err != nil {
		return err
	}
	writeup, _ := json.MarshalIndent(content.Writeup, "", "  ")
	fmt.Printf("Subject: %s\n\nModel output (%s):\n%s\n\n%s", msg.Subject, issue.Model, writeup, msg.Text)
	if htmlPath != "" {
		return os.WriteFile(htmlPath, []byte(msg.HTML), 0o644)
	}
	return nil
}

// writeHTML writes a saved issue's HTML email to path for -html. It renders
// with a placeholder recipient and no unsubscribe token, so the footer links
// to the sign-up page.
func writeHTML(svc *newsletter.Service, issue *models.NewsletterIssue, path string) error {
	msg, err := svc.RenderIssue(issue, "preview@example.com", "")
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(msg.HTML), 0o644)
}

// missingWriter lets a re-run send an already saved issue without a model,
// and explains the problem when a new issue needs writing.
type missingWriter struct{}

func (missingWriter) ChatJSON(context.Context, string, string, json.RawMessage, any) error {
	return errors.New("no model is configured (set LLM_PROVIDER and its URL or API key), and this week's issue hasn't been written yet")
}
