package mail

import (
	"crypto/x509"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

// Config describes the mail server and the sender.
type Config struct {
	Host string
	Port int
	// Username and Password are optional: the Google Workspace SMTP relay can
	// authenticate by the sender's IP instead.
	Username string
	Password string
	From     mail.Address
	// Timeout limits one whole delivery, from connecting to acceptance.
	Timeout time.Duration
	// Insecure sends without TLS. It is only for a local mail catcher.
	Insecure bool

	// rootCAs replaces the system's trusted CAs. Tests use it for a fake server.
	rootCAs *x509.CertPool
}

// ConfigFromEnv reads SMTP_* and MAIL_FROM through getenv. It returns nil and
// no error when SMTP_HOST is unset, meaning email is disabled. Every problem is
// reported at once; errors name the variable but never include its value.
func ConfigFromEnv(getenv func(string) string) (*Config, error) {
	get := func(name, fallback string) string {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			return v
		}
		return fallback
	}
	host := get("SMTP_HOST", "")
	if host == "" {
		return nil, nil
	}

	var errs []error
	fail := func(name, problem string) { errs = append(errs, fmt.Errorf("%s %s", name, problem)) }

	cfg := Config{
		Host:     host,
		Username: get("SMTP_USERNAME", ""),
		Password: get("SMTP_PASSWORD", ""),
	}

	port, err := strconv.Atoi(get("SMTP_PORT", "587"))
	if err != nil || port < 1 || port > 65535 {
		fail("SMTP_PORT", "must be a whole number from 1 to 65535")
	}
	cfg.Port = port

	timeout, err := time.ParseDuration(get("SMTP_TIMEOUT", "30s"))
	if err != nil || timeout < time.Second || timeout > 5*time.Minute {
		fail("SMTP_TIMEOUT", "must be a duration such as 30s, from 1s to 5m")
	}
	cfg.Timeout = timeout

	if from := get("MAIL_FROM", ""); from == "" {
		fail("MAIL_FROM", "is required")
	} else if addr, err := mail.ParseAddress(from); err != nil {
		fail("MAIL_FROM", "must be one email address")
	} else {
		cfg.From = *addr
	}

	hasUser, hasPass := cfg.Username != "", cfg.Password != ""
	switch get("SMTP_TLS_MODE", "starttls") {
	case "starttls":
		if hasUser != hasPass {
			fail("SMTP_USERNAME", "and SMTP_PASSWORD must be set together, or both left empty for IP-authenticated relays")
		}
	case "none":
		cfg.Insecure = true
		if hasUser || hasPass {
			fail("SMTP_TLS_MODE", "is none, so SMTP_USERNAME and SMTP_PASSWORD must be empty: credentials are never sent unencrypted")
		}
	default:
		fail("SMTP_TLS_MODE", "must be starttls or none")
	}

	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &cfg, nil
}
