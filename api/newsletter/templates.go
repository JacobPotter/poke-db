package newsletter

import (
	"embed"
	htmltemplate "html/template"
	texttemplate "text/template"
)

// templateFS holds every email template. Each HTML email is parsed together
// with layout.html.tmpl, the shared shell, and rendered with
// ExecuteTemplate(w, "layout", data); each text part stands alone.
//
//go:embed templates/*.tmpl
var templateFS embed.FS

const htmlLayout = "templates/layout.html.tmpl"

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
	return htmltemplate.Must(htmltemplate.New(name).Funcs(htmlFuncs).
		ParseFS(templateFS, htmlLayout, "templates/"+name))
}

// mustText parses one plain-text part; Execute renders it directly.
func mustText(name string) *texttemplate.Template {
	return texttemplate.Must(texttemplate.New(name).ParseFS(templateFS, "templates/"+name))
}
