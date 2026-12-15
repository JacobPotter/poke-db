package newsletter

import (
	"bytes"
	htmltemplate "html/template"
	texttemplate "text/template"

	pokemail "github.com/JacobPotter/poke-db/api/mail"
)

const confirmationSubject = "Confirm your PokeDB Pokémon of the Week subscription"

type confirmationData struct {
	ConfirmURL string
	HomeURL    string
	TTLHours   int
}

var confirmationText = texttemplate.Must(texttemplate.New("confirm.txt").Parse(`Hi Trainer!

Someone (hopefully you) asked to get PokeDB's Pokémon of the Week by email.
Each week we pick a random Pokémon and send you a fact sheet about it.

Confirm your subscription here:
{{.ConfirmURL}}

This link works for {{.TTLHours}} hours. If you didn't sign up, ignore this
email and you won't hear from us again.

-- PokeDB
{{.HomeURL}}
`))

var confirmationHTML = htmltemplate.Must(htmltemplate.New("confirm.html").Parse(`<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Confirm your subscription</title></head>
<body style="margin:0;padding:0;background:#f1f5f9;font-family:Helvetica,Arial,sans-serif;color:#0f172a;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f1f5f9;padding:24px 12px;">
<tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:520px;background:#ffffff;border-radius:16px;overflow:hidden;border:1px solid #e2e8f0;">
<tr><td style="background:#dc2626;padding:20px 24px;color:#ffffff;font-size:20px;font-weight:bold;letter-spacing:0.5px;">PokeDB &middot; Pokémon of the Week</td></tr>
<tr><td style="padding:24px;font-size:16px;line-height:1.5;">
<p style="margin:0 0 12px;">Hi Trainer!</p>
<p style="margin:0 0 20px;">Someone (hopefully you) asked to get PokeDB's Pokémon of the Week by email. Each week we pick a random Pokémon and send you a fact sheet about it.</p>
<p style="margin:0 0 20px;text-align:center;"><a href="{{.ConfirmURL}}" style="display:inline-block;background:#fbbf24;color:#0f172a;text-decoration:none;font-weight:bold;padding:12px 24px;border-radius:12px;">Confirm subscription</a></p>
<p style="margin:0 0 12px;font-size:13px;color:#475569;">Or paste this link into your browser:<br><a href="{{.ConfirmURL}}" style="color:#0369a1;word-break:break-all;">{{.ConfirmURL}}</a></p>
<p style="margin:0;font-size:13px;color:#475569;">This link works for {{.TTLHours}} hours. If you didn't sign up, ignore this email and you won't hear from us again.</p>
</td></tr>
<tr><td style="padding:16px 24px;background:#f8fafc;font-size:12px;color:#64748b;"><a href="{{.HomeURL}}" style="color:#64748b;">PokeDB</a></td></tr>
</table>
</td></tr>
</table>
</body>
</html>
`))

func (s *Service) confirmationMessage(email, token string) pokemail.Message {
	data := confirmationData{
		ConfirmURL: s.PageURL("confirm", token),
		HomeURL:    s.baseURL.String(),
		TTLHours:   int(ConfirmTTL.Hours()),
	}
	var text, html bytes.Buffer
	// The templates are fixed and their data is plain strings, so they can't fail.
	_ = confirmationText.Execute(&text, data)
	_ = confirmationHTML.Execute(&html, data)
	return pokemail.Message{
		To:      email,
		Subject: confirmationSubject,
		Text:    text.String(),
		HTML:    html.String(),
	}
}
