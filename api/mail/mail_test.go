package mail

import (
	"bufio"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// fakeSMTP is a scripted plaintext mail server on localhost, trimmed from the
// wwsd-site contact service's tests. replies overrides the response to a verb.
type fakeSMTP struct {
	replies map[string]string

	mu       sync.Mutex
	commands []string
	data     string
}

func (s *fakeSMTP) start(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Go(func() { s.serve(conn) })
		}
	})
	t.Cleanup(func() { _ = ln.Close(); wg.Wait() })
	return ln.Addr().(*net.TCPAddr).Port
}

func (s *fakeSMTP) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(conn)
	reply := func(verb, normal string) bool {
		if v, ok := s.replies[verb]; ok {
			normal = v
		}
		_, err := io.WriteString(conn, normal+"\r\n")
		return err == nil
	}
	if !reply("GREETING", "220 fake") {
		return
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		s.mu.Lock()
		s.commands = append(s.commands, line)
		s.mu.Unlock()
		verb, _, _ := strings.Cut(strings.ToUpper(line), " ")
		ok := true
		switch verb {
		case "EHLO":
			ok = reply("EHLO", "250-fake\r\n250-8BITMIME\r\n250 SMTPUTF8")
		case "DATA":
			if !reply("DATA", "354 go") {
				return
			}
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(strings.TrimPrefix(l, "."))
			}
			s.mu.Lock()
			s.data = b.String()
			s.mu.Unlock()
			ok = reply("BODY", "250 accepted")
		case "QUIT":
			reply("QUIT", "221 bye")
			return
		default:
			ok = reply(verb, "250 ok")
		}
		if !ok {
			return
		}
	}
}

func (s *fakeSMTP) sent() ([]string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.commands...), s.data
}

func newSender(t *testing.T, port int) *SMTPSender {
	t.Helper()
	sender, err := NewSMTPSender(Config{
		Host: "127.0.0.1", Port: port, Insecure: true, Timeout: 5 * time.Second,
		From: mail.Address{Name: "PokeDB", Address: "newsletter@pokedb.example"},
	})
	require.NoError(t, err)
	return sender
}

func TestSendMultipartWithHeaders(t *testing.T) {
	srv := &fakeSMTP{}
	sender := newSender(t, srv.start(t))
	err := sender.Send(t.Context(), Message{
		To:      "Ash <ash@example.com>",
		Subject: "Pokémon of the week:\r\nBcc: evil@example.com",
		Text:    "Plain body",
		HTML:    "<p>HTML body</p>",
		Headers: map[string]string{
			"list-unsubscribe":      "<https://pokedb.example/unsubscribe?token=abc>",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
		Bulk: true,
	})
	require.NoError(t, err)

	commands, data := srv.sent()
	all := strings.Join(commands, "\n")
	require.Contains(t, all, "EHLO pokedb.example")
	require.Contains(t, all, "MAIL FROM:<newsletter@pokedb.example>")
	require.Contains(t, all, "RCPT TO:<ash@example.com>")
	require.NotContains(t, all, "evil@example.com")

	msg, err := mail.ReadMessage(strings.NewReader(data))
	require.NoError(t, err)
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	require.NoError(t, err)
	require.Equal(t, "Pokémon of the week:  Bcc: evil@example.com", subject, "line breaks can't inject headers")
	require.Empty(t, msg.Header.Get("Bcc"))
	require.Equal(t, "<https://pokedb.example/unsubscribe?token=abc>", msg.Header.Get("List-Unsubscribe"))
	require.Equal(t, "List-Unsubscribe=One-Click", msg.Header.Get("List-Unsubscribe-Post"))
	require.Equal(t, "bulk", msg.Header.Get("Precedence"))
	require.Regexp(t, `^<[A-Z2-7]{26}@pokedb\.example>$`, msg.Header.Get("Message-Id"))

	mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	require.NoError(t, err)
	require.Equal(t, "multipart/alternative", mediaType)
	parts := map[string]string{}
	reader := multipart.NewReader(msg.Body, params["boundary"])
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		body, err := io.ReadAll(quotedprintable.NewReader(part))
		require.NoError(t, err)
		contentType, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		parts[contentType] = strings.TrimSpace(string(body))
	}
	require.Equal(t, map[string]string{"text/plain": "Plain body", "text/html": "<p>HTML body</p>"}, parts)
}

func TestSendRejectedReportsCodeWithoutServerText(t *testing.T) {
	srv := &fakeSMTP{replies: map[string]string{"RCPT": "550 5.1.1 ash@example.com does not exist"}}
	sender := newSender(t, srv.start(t))
	err := sender.Send(t.Context(), Message{To: "ash@example.com", Subject: "Hi", Text: "Hi"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "550")
	require.NotContains(t, err.Error(), "ash@example.com", "errors must be safe to log")
}

func TestSendValidatesMessage(t *testing.T) {
	sender := newSender(t, 1)
	require.ErrorContains(t, sender.Send(t.Context(), Message{To: "not an address", Text: "x"}), "recipient")
	require.ErrorContains(t, sender.Send(t.Context(), Message{To: "ash@example.com"}), "text body")
}

func TestMemorySender(t *testing.T) {
	m := &MemorySender{}
	require.NoError(t, m.Send(t.Context(), Message{To: "a@example.com"}))
	require.Len(t, m.Sent(), 1)
	m.Reset()
	require.Empty(t, m.Sent())
}

func TestConfigFromEnv(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(name string) string { return vars[name] }
	}

	cfg, err := ConfigFromEnv(env(nil))
	require.NoError(t, err)
	require.Nil(t, cfg, "unset SMTP_HOST disables email")

	// The Google Workspace SMTP relay, authenticated by IP.
	cfg, err = ConfigFromEnv(env(map[string]string{
		"SMTP_HOST": "smtp-relay.gmail.com", "MAIL_FROM": "PokeDB <newsletter@example.com>",
	}))
	require.NoError(t, err)
	require.Equal(t, Config{
		Host: "smtp-relay.gmail.com", Port: 587, Timeout: 30 * time.Second,
		From: mail.Address{Name: "PokeDB", Address: "newsletter@example.com"},
	}, *cfg)

	cfg, err = ConfigFromEnv(env(map[string]string{
		"SMTP_HOST": "mailpit", "SMTP_PORT": "1025", "SMTP_TLS_MODE": "none", "MAIL_FROM": "a@example.com",
	}))
	require.NoError(t, err)
	require.True(t, cfg.Insecure)

	_, err = ConfigFromEnv(env(map[string]string{
		"SMTP_HOST": "mailpit", "SMTP_TLS_MODE": "none", "SMTP_USERNAME": "u", "SMTP_PASSWORD": "secret",
		"SMTP_PORT": "99999", "SMTP_TIMEOUT": "soon",
	}))
	require.Error(t, err)
	for _, name := range []string{"SMTP_TLS_MODE", "SMTP_PORT", "SMTP_TIMEOUT", "MAIL_FROM"} {
		require.ErrorContains(t, err, name)
	}
	require.NotContains(t, err.Error(), "secret")

	_, err = ConfigFromEnv(env(map[string]string{
		"SMTP_HOST": "smtp.gmail.com", "SMTP_USERNAME": "u", "MAIL_FROM": "a@example.com",
	}))
	require.ErrorContains(t, err, "set together")
}
