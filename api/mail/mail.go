// Package mail sends email over SMTP. It is ported from the wwsd-site contact
// service's mailer, with multipart bodies, extra headers and optional
// credentials so the Google Workspace SMTP relay can authenticate by IP.
package mail

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"sync"
	"time"
	"unicode"

	gomail "github.com/wneessen/go-mail"
)

// --- Transport: message and sender contract ---

// Message is one email to one recipient. Text is required; HTML, when set,
// is sent as the alternative part.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
	// Headers are extra headers such as List-Unsubscribe.
	Headers map[string]string
	// Bulk marks the message as bulk mail (Precedence: bulk).
	Bulk bool
}

// Sender delivers messages.
type Sender interface {
	// Send returns nil only once the mail server has accepted the message.
	Send(ctx context.Context, msg Message) error
}

// --- Transport: SMTP delivery ---

// SMTPSender sends each message on its own SMTP connection. It is safe for
// concurrent use.
type SMTPSender struct {
	cfg  Config
	opts []gomail.Option
}

var _ Sender = (*SMTPSender)(nil)

// NewSMTPSender returns a sender. It doesn't contact the mail server.
func NewSMTPSender(cfg Config) (*SMTPSender, error) {
	s := &SMTPSender{cfg: cfg, opts: []gomail.Option{
		gomail.WithPort(cfg.Port),
		gomail.WithTimeout(cfg.Timeout),
		// The Workspace relay checks the HELO name against the sending domain.
		gomail.WithHELO(domain(cfg.From.Address)),
		gomail.WithoutNoop(),
		// Each connection carries one message, so there's nothing to reset.
		gomail.WithoutRset(),
	}}
	if cfg.Insecure {
		s.opts = append(s.opts, gomail.WithTLSPolicy(gomail.NoTLS))
	} else {
		s.opts = append(s.opts, gomail.WithTLSPolicy(gomail.TLSMandatory))
	}
	if cfg.rootCAs != nil {
		s.opts = append(s.opts, gomail.WithTLSConfig(&tls.Config{
			ServerName: cfg.Host, MinVersion: tls.VersionTLS12, RootCAs: cfg.rootCAs,
		}))
	}
	if cfg.Username != "" {
		s.opts = append(s.opts,
			gomail.WithSMTPAuth(gomail.SMTPAuthAutoDiscover),
			gomail.WithUsername(cfg.Username),
			gomail.WithPassword(cfg.Password))
	}
	if _, err := gomail.NewClient(cfg.Host, s.opts...); err != nil {
		return nil, fmt.Errorf("configure SMTP client: %w", err)
	}
	return s, nil
}

// Send delivers msg. Errors never contain addresses or the server's own text,
// which can quote them, so they are safe to log.
func (s *SMTPSender) Send(ctx context.Context, msg Message) error {
	m, err := s.message(msg)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	deadline, _ := ctx.Deadline()

	opts := append(s.opts[:len(s.opts):len(s.opts)], gomail.WithDialContextFunc(
		func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			return &deadlineConn{Conn: conn, latest: deadline}, nil
		}))
	client, err := gomail.NewClient(s.cfg.Host, opts...)
	if err != nil {
		return errors.New("smtp: invalid client configuration")
	}

	session, err := client.DialToSMTPClientWithContext(ctx)
	if err != nil {
		return describe("connecting or signing in", err, deadline)
	}
	err = client.SendWithSMTPClient(session, m)
	if m.IsDelivered() {
		// The server has the message, so nothing after this point is a failure.
		_ = session.UpdateDeadline(time.Second)
		_ = client.CloseWithSMTPClient(session)
		return nil
	}
	_ = session.Close()
	if err == nil {
		return errors.New("smtp: server did not confirm delivery")
	}
	return describe("sending", err, deadline)
}

func (s *SMTPSender) message(msg Message) (*gomail.Msg, error) {
	to, err := mail.ParseAddress(msg.To)
	if err != nil {
		return nil, errors.New("mail: invalid recipient address")
	}
	if msg.Text == "" {
		return nil, errors.New("mail: message has no text body")
	}
	m := gomail.NewMsg(gomail.WithNoDefaultUserAgent())
	m.FromMailAddress(&s.cfg.From)
	m.ToMailAddress(to)
	m.Subject(singleLine(msg.Subject))
	// The default ID names the local host (a pod name in Kubernetes).
	m.SetMessageIDWithValue(rand.Text() + "@" + domain(s.cfg.From.Address))
	m.SetDate()
	if msg.Bulk {
		m.SetBulk()
	}
	for name, value := range msg.Headers {
		m.SetGenHeader(gomail.Header(textproto.CanonicalMIMEHeaderKey(name)), singleLine(value))
	}
	m.SetBodyString(gomail.TypeTextPlain, msg.Text)
	if msg.HTML != "" {
		m.AddAlternativeString(gomail.TypeTextHTML, msg.HTML)
	}
	return m, nil
}

// --- Helpers: header safety and error descriptions ---

// singleLine drops control characters so a value can't start a new header.
func singleLine(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s))
}

func domain(address string) string {
	return address[strings.LastIndexByte(address, '@')+1:]
}

// describe reduces an SMTP error to its stage and cause.
func describe(stage string, err error, deadline time.Time) error {
	code := 0
	if sendErr, ok := errors.AsType[*gomail.SendError](err); ok {
		stage, code = sendErr.Reason.String(), sendErr.ErrorCode()
	} else if protoErr, ok := errors.AsType[*textproto.Error](err); ok {
		code = protoErr.Code
	}

	cause := "connection or protocol error"
	if code != 0 {
		cause = fmt.Sprintf("server replied %d", code)
	} else if _, ok := errors.AsType[*net.DNSError](err); ok {
		cause = "DNS lookup failed"
	} else if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		cause = "TLS certificate not trusted"
	} else if netErr, ok := errors.AsType[net.Error](err); ok && netErr.Timeout() || !time.Now().Before(deadline) {
		cause = "timed out"
	}
	return fmt.Errorf("smtp: %s: %s", stage, cause)
}

// deadlineConn stops the SMTP library from extending the connection's deadline
// past the limit for the whole delivery.
type deadlineConn struct {
	net.Conn
	latest time.Time
}

func (c *deadlineConn) SetDeadline(t time.Time) error {
	if t.IsZero() || t.After(c.latest) {
		t = c.latest
	}
	return c.Conn.SetDeadline(t)
}

// --- Wiring: in-memory sender for tests and dry runs ---

// MemorySender records messages instead of sending them. It is for tests.
type MemorySender struct {
	mu   sync.Mutex
	sent []Message
	// Err, when set, is returned by Send and the message is not recorded.
	Err error
}

var _ Sender = (*MemorySender)(nil)

// Send records msg.
func (m *MemorySender) Send(_ context.Context, msg Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return m.Err
	}
	m.sent = append(m.sent, msg)
	return nil
}

// Sent returns the recorded messages.
func (m *MemorySender) Sent() []Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Message(nil), m.sent...)
}

// Reset forgets the recorded messages.
func (m *MemorySender) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = nil
}
