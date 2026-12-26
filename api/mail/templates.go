package mail

import (
	"embed"
	htmltemplate "html/template"
	"io/fs"
	"path"
)

// layoutFS holds layout.html.tmpl, the shell every HTML email shares: a
// full-width background with one centered card.
//
//go:embed templates/layout.html.tmpl
var layoutFS embed.FS

// HTMLTemplate parses the HTML email at name in fsys together with the shared
// layout. Render the result with ExecuteTemplate(w, "layout", data). The email
// defines "title" and "card", and may define "width" and "preheader".
func HTMLTemplate(funcs htmltemplate.FuncMap, fsys fs.FS, name string) (*htmltemplate.Template, error) {
	t, err := htmltemplate.New(path.Base(name)).Funcs(funcs).ParseFS(layoutFS, "templates/layout.html.tmpl")
	if err != nil {
		return nil, err
	}
	return t.ParseFS(fsys, name)
}
