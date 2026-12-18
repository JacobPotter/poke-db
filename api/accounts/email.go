package accounts

import (
	"bytes"
	"embed"
	htmltemplate "html/template"
	"net/url"
	texttemplate "text/template"

	pokemail "github.com/JacobPotter/poke-db/api/mail"
)

// --- Output: the emailed password link ---

// linkKind is why a password link was sent. Each kind has its own wording.
type linkKind string

const (
	linkSignup            linkKind = "sign-up"
	linkReset             linkKind = "password reset"
	linkAlreadyRegistered linkKind = "already registered"
)

// templateFS holds the account emails. The HTML part is parsed with the
// shared layout in package mail.
//
//go:embed templates/*.tmpl
var templateFS embed.FS

var (
	passwordLinkText = texttemplate.Must(texttemplate.New("password_link.txt.tmpl").
				ParseFS(templateFS, "templates/password_link.txt.tmpl"))
	passwordLinkHTML = htmltemplate.Must(pokemail.HTMLTemplate(nil, templateFS, "templates/password_link.html.tmpl"))
)

type passwordLinkData struct {
	Subject  string
	Heading  string
	Intro    string
	Button   string
	LinkURL  string
	HomeURL  string
	Validity string
	Ignore   string
}

var passwordLinkCopy = map[linkKind]passwordLinkData{
	linkSignup: {
		Subject:  "Finish creating your PokeDB account",
		Heading:  "Welcome, Trainer!",
		Intro:    "Someone (hopefully you) started creating a PokeDB account with this address. Choose a password to finish.",
		Button:   "Choose a password",
		Validity: "This link works for 24 hours.",
		Ignore:   "If you didn't sign up, ignore this email and no account will be created.",
	},
	linkReset: {
		Subject:  "Reset your PokeDB password",
		Heading:  "Reset your password",
		Intro:    "Someone (hopefully you) asked to reset the password for your PokeDB account.",
		Button:   "Choose a new password",
		Validity: "This link works for 1 hour and can be used once.",
		Ignore:   "If you didn't ask, ignore this email and your password stays the same.",
	},
	linkAlreadyRegistered: {
		Subject:  "You already have a PokeDB account",
		Heading:  "You already have an account",
		Intro:    "Someone (hopefully you) tried to sign up for PokeDB with this address, but it already has an account. Sign in with your password, or choose a new one here.",
		Button:   "Choose a new password",
		Validity: "This link works for 1 hour and can be used once.",
		Ignore:   "If this wasn't you, ignore this email. Nothing has changed.",
	},
}

func (s *Service) passwordLinkMessage(email, token string, kind linkKind) pokemail.Message {
	data := passwordLinkCopy[kind]
	data.LinkURL = s.pageURL("password", token)
	data.HomeURL = s.baseURL.String()
	var text, html bytes.Buffer
	// The templates are fixed and their data is plain strings, so they can't fail.
	_ = passwordLinkText.Execute(&text, data)
	_ = passwordLinkHTML.ExecuteTemplate(&html, "layout", data)
	return pokemail.Message{To: email, Subject: data.Subject, Text: text.String(), HTML: html.String()}
}

// pageURL returns the account page on the public site with one query value.
// Links land on the page, not the API, so mail scanners that fetch URLs
// can't use them.
func (s *Service) pageURL(key, value string) string {
	u := *s.baseURL
	u.Path += "/account"
	u.RawQuery = url.Values{key: {value}}.Encode()
	return u.String()
}
