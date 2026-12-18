package newsletter

import (
	"embed"
	htmltemplate "html/template"
	texttemplate "text/template"

	pokemail "github.com/JacobPotter/poke-db/api/mail"
)

// templateFS holds the newsletter's email templates. Each HTML email is parsed
// together with the shared layout in package mail and rendered with
// ExecuteTemplate(w, "layout", data); each text part stands alone.
//
//go:embed templates/*.tmpl
var templateFS embed.FS

// htmlFuncs are available to every HTML email.
var htmlFuncs = htmltemplate.FuncMap{
	"typeColor": typeColor,
	// Colours come from typeColors, never from data, so they are safe CSS.
	"css": func(s string) htmltemplate.CSS { return htmltemplate.CSS(s) },
}

var (
	confirmationText = mustText("confirmation.txt.tmpl")
	confirmationHTML = mustHTML("confirmation.html.tmpl")
	issueText        = mustText("issue.txt.tmpl")
	issueHTML        = mustHTML("issue.html.tmpl")
)

// mustHTML parses one HTML email with the shared layout. A broken template is
// a programming error, so it panics at startup instead of on the first send.
func mustHTML(name string) *htmltemplate.Template {
	return htmltemplate.Must(pokemail.HTMLTemplate(htmlFuncs, templateFS, "templates/"+name))
}

// mustText parses one plain-text part; Execute renders it directly.
func mustText(name string) *texttemplate.Template {
	return texttemplate.Must(texttemplate.New(name).ParseFS(templateFS, "templates/"+name))
}
