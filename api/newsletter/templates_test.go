package newsletter

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The layout's blocks are overridable per email: these check each email gets
// the shell plus its own title, width and preheader.
func TestEmailTemplatesUseSharedLayout(t *testing.T) {
	u, err := url.Parse("https://poke.example.com")
	require.NoError(t, err)
	confirm := (&Service{baseURL: u}).confirmationMessage("ash@example.com", "tok")

	_, issueHTML, err := renderIssue(issueView{
		Facts:   Facts{PromptFacts: PromptFacts{Name: "Bulbasaur", Genus: "Seed Pokémon", Types: []string{"grass"}}},
		Writeup: Writeup{Headline: "Meet <Bulbasaur>", Intro: "Preview & intro", FunFacts: []string{"F"}},
	})
	require.NoError(t, err)

	for name, html := range map[string]string{"confirmation": confirm.HTML, "issue": issueHTML} {
		require.True(t, strings.HasPrefix(html, "<!doctype html>\n"), name)
		require.True(t, strings.HasSuffix(html, "</body>\n</html>\n"), name)
		require.Equal(t, 1, strings.Count(html, "<html"), name)
		require.NotContains(t, html, "{{", name)
	}

	require.Contains(t, confirm.HTML, "<title>Confirm your subscription</title>")
	require.Contains(t, confirm.HTML, "max-width:520px")
	require.NotContains(t, confirm.HTML, "display:none", "the confirmation has no preheader")
	require.Contains(t, confirm.HTML, `href="https://poke.example.com/newsletter?confirm=tok"`)
	require.True(t, strings.HasPrefix(confirm.Text, "Hi Trainer!\n"), "the text template's comment leaves no blank line")

	require.Contains(t, issueHTML, "<title>Meet &lt;Bulbasaur&gt;</title>", "the title is escaped in the shared layout")
	require.Contains(t, issueHTML, "max-width:600px")
	require.Contains(t, issueHTML, `<div style="display:none;max-height:0;overflow:hidden;">Preview &amp; intro</div>`)
	require.Contains(t, issueHTML, "background:#5f9e3a", "typeColor and css work inside the card")
}
