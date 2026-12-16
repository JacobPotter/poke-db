package newsletter

import (
	"bytes"

	pokemail "github.com/JacobPotter/poke-db/api/mail"
)

const confirmationSubject = "Confirm your PokeDB Pokémon of the Week subscription"

type confirmationData struct {
	ConfirmURL string
	HomeURL    string
	TTLHours   int
}

func (s *Service) confirmationMessage(email, token string) pokemail.Message {
	data := confirmationData{
		ConfirmURL: s.PageURL("confirm", token),
		HomeURL:    s.baseURL.String(),
		TTLHours:   int(ConfirmTTL.Hours()),
	}
	var text, html bytes.Buffer
	// The templates are fixed and their data is plain strings, so they can't fail.
	_ = confirmationText.Execute(&text, data)
	_ = confirmationHTML.ExecuteTemplate(&html, "layout", data)
	return pokemail.Message{
		To:      email,
		Subject: confirmationSubject,
		Text:    text.String(),
		HTML:    html.String(),
	}
}
