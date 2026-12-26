package accounts

import (
	"bytes"
	"embed"
	htmltemplate "html/template"
	"net/url"
	texttemplate "text/template"

	pokemail "github.com/JacobPotter/poke-db/api/mail"
)

// --- Output: emails with one link ---

// linkKind is why an email was sent. Each kind has its own wording.
type linkKind string

const (
	linkSignup            linkKind = "sign-up"
	linkReset             linkKind = "password reset"
	linkAlreadyRegistered linkKind = "already registered"
	linkChangeEmail       linkKind = "email change"
	linkEmailChanged      linkKind = "email changed"
	linkProviderLinked    linkKind = "provider linked"
)

// templateFS holds the account emails. The HTML part is parsed with the
// shared layout in package mail.
//
//go:embed templates/*.tmpl
var templateFS embed.FS

var (
	linkText = texttemplate.Must(texttemplate.New("link.txt.tmpl").
			ParseFS(templateFS, "templates/link.txt.tmpl"))
	linkHTML = htmltemplate.Must(pokemail.HTMLTemplate(nil, templateFS, "templates/link.html.tmpl"))
)

type linkData struct {
	Subject  string
	Heading  string
	Intro    string
	Button   string
	LinkURL  string
	HomeURL  string
	Validity string
	Ignore   string
}

var linkCopy = map[linkKind]linkData{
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
		Intro:    "Someone (hopefully you) tried to sign up for PokeDB with this address, but it already has an account. Sign in as usual, or choose a new password here.",
		Button:   "Choose a new password",
		Validity: "This link works for 1 hour and can be used once.",
		Ignore:   "If this wasn't you, ignore this email. Nothing has changed.",
	},
	linkChangeEmail: {
		Subject:  "Confirm your new PokeDB email address",
		Heading:  "Confirm your new address",
		Intro:    "Someone (hopefully you) asked to use this address for their PokeDB account.",
		Button:   "Use this address",
		Validity: "This link works for 1 hour and can be used once.",
		Ignore:   "If you didn't ask, ignore this email and nothing will change.",
	},
	linkEmailChanged: {
		Subject: "Your PokeDB email address changed",
		Heading: "Your email address changed",
		Intro: "Your PokeDB account now uses a different email address, so you can no longer sign in with this one and your password. " +
			"A linked Google or GitHub login still works: check them in Settings.",
		Button: "Open PokeDB",
		Ignore: "If you didn't do this, reply to this email.",
	},
	linkProviderLinked: {
		Subject: "A new sign-in was added to your PokeDB account",
		Heading: "A new sign-in was added",
		Intro:   "A Google or GitHub login was just linked to your PokeDB account, so it can now sign in to it.",
		Button:  "Check your sign-ins",
		Ignore:  "If you didn't do this, unlink it under Settings and change your password.",
	},
}

// linkMessage builds an account email whose button opens linkURL.
func (s *Service) linkMessage(to, linkURL string, kind linkKind) pokemail.Message {
	data := linkCopy[kind]
	data.LinkURL = linkURL
	data.HomeURL = s.baseURL.String()
	var text, html bytes.Buffer
	// The templates are fixed and their data is plain strings, so they can't fail.
	_ = linkText.Execute(&text, data)
	_ = linkHTML.ExecuteTemplate(&html, "layout", data)
	return pokemail.Message{To: to, Subject: data.Subject, Text: text.String(), HTML: html.String()}
}

// AccountURL returns the account page on the public site. Emailed links land on
// the page, not the API, so mail scanners that fetch URLs can't use them.
func (s *Service) AccountURL(query url.Values) string {
	u := *s.baseURL
	u.Path += "/account"
	u.RawQuery = query.Encode()
	return u.String()
}
