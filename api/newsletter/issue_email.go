package newsletter

import (
	"bytes"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
)

type issueView struct {
	Facts          Facts
	Writeup        Writeup
	Week           string
	UnsubscribeURL string
	HomeURL        string
}

type statRow struct {
	Label string
	Value int
	// Percent is the bar width; 255 is the highest base stat in the games.
	Percent int
}

func (v issueView) Stats() []statRow {
	s := v.Facts.BaseStats
	rows := []statRow{
		{"HP", s.HP, 0}, {"Attack", s.Attack, 0}, {"Defense", s.Defense, 0},
		{"Sp. Atk", s.SpecialAttack, 0}, {"Sp. Def", s.SpecialDefense, 0}, {"Speed", s.Speed, 0},
	}
	for i := range rows {
		rows[i].Percent = max(2, min(100, rows[i].Value*100/255))
	}
	return rows
}

func (v issueView) AbilityList() string {
	names := make([]string, 0, len(v.Facts.Abilities))
	for _, a := range v.Facts.Abilities {
		if a.Hidden {
			names = append(names, a.Name+" (hidden)")
		} else {
			names = append(names, a.Name)
		}
	}
	return strings.Join(names, ", ")
}

func (v issueView) TypeList() string {
	names := make([]string, 0, len(v.Facts.Types))
	for _, t := range v.Facts.Types {
		names = append(names, capitalize(t))
	}
	return strings.Join(names, " / ")
}

func (v issueView) Height() string { return fmt.Sprintf("%.1f m", v.Facts.HeightM) }
func (v issueView) Weight() string { return fmt.Sprintf("%.1f kg", v.Facts.WeightKg) }

func (v issueView) PokedexEntry() string {
	if len(v.Facts.FlavorTexts) == 0 {
		return ""
	}
	return v.Facts.FlavorTexts[0]
}

func (v issueView) Rarity() string {
	switch {
	case v.Facts.Mythical:
		return "Mythical"
	case v.Facts.Legendary:
		return "Legendary"
	case v.Facts.Baby:
		return "Baby Pokémon"
	}
	return ""
}

// typeColors are the usual type badge colours.
var typeColors = map[string]string{
	"normal": "#a8a77a", "fire": "#ee8130", "water": "#6390f0", "electric": "#d4a71a",
	"grass": "#5f9e3a", "ice": "#5fb8b4", "fighting": "#c22e28", "poison": "#a33ea1",
	"ground": "#b8963f", "flying": "#8f7fd6", "psychic": "#f95587", "bug": "#8a9a1b",
	"rock": "#a8932f", "ghost": "#735797", "dragon": "#6f35fc", "dark": "#705746",
	"steel": "#8d8da6", "fairy": "#d685ad",
}

func typeColor(name string) string {
	if c, ok := typeColors[name]; ok {
		return c
	}
	return "#64748b"
}

const issueTextTemplate = `POKÉMON OF THE WEEK · Week of {{.Week}}

{{.Writeup.Headline}}

{{.Facts.Name}} · {{.Facts.Genus}}{{with .Rarity}} · {{.}}{{end}}

{{.Writeup.Intro}}

FACT FILE
Type:       {{.TypeList}}
Height:     {{.Height}}
Weight:     {{.Weight}}
Abilities:  {{.AbilityList}}
{{- with .Facts.Habitat}}
Habitat:    {{.}}{{end}}
{{- with .Facts.Generation}}
Introduced: {{.}}{{end}}

BASE STATS
{{range .Stats}}{{printf "%-9s %3d" .Label .Value}}
{{end}}{{printf "%-9s %3d" "Total" .Facts.StatTotal}}

FUN FACTS
{{range .Writeup.FunFacts}}- {{.}}
{{end}}
{{- with .Writeup.BattleTip}}
BATTLE TIP
{{.}}
{{end}}
{{- with .PokedexEntry}}
FROM THE POKÉDEX
"{{.}}"
{{end}}
See {{.Facts.Name}} on PokeDB: {{.Facts.PageURL}}

--
Fun facts and tips are written by a small AI model from PokeDB's data; the fact file and stats come straight from the data.
You're getting this because you subscribed to PokeDB's Pokémon of the Week.
Unsubscribe: {{.UnsubscribeURL}}
`

const issueHTMLTemplate = `<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Writeup.Headline}}</title></head>
<body style="margin:0;padding:0;background:#f1f5f9;font-family:Helvetica,Arial,sans-serif;color:#0f172a;">
<div style="display:none;max-height:0;overflow:hidden;">{{.Writeup.Intro}}</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f1f5f9;padding:24px 12px;">
<tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:600px;background:#ffffff;border-radius:16px;overflow:hidden;border:1px solid #e2e8f0;">
<tr><td style="background:#dc2626;padding:16px 24px;color:#ffffff;">
  <div style="font-size:13px;letter-spacing:1px;text-transform:uppercase;opacity:0.9;">PokeDB · Pokémon of the Week</div>
  <div style="font-size:13px;opacity:0.9;">Week of {{.Week}}</div>
</td></tr>
{{- with .Facts.ArtworkURL}}
<tr><td align="center" style="background:#0c4a6e;padding:24px;">
  <img src="{{.}}" width="240" height="240" alt="" style="display:block;width:240px;height:240px;max-width:100%;">
</td></tr>
{{- end}}
<tr><td style="padding:24px 24px 8px;">
  <h1 style="margin:0;font-size:28px;line-height:1.2;">{{.Facts.Name}}</h1>
  <div style="margin:4px 0 12px;color:#475569;font-size:15px;">{{.Facts.Genus}}{{with .Rarity}} · <strong style="color:#b45309;">{{.}}</strong>{{end}}</div>
  <div>{{range .Facts.Types}}<span style="display:inline-block;margin:0 6px 6px 0;padding:4px 12px;border-radius:999px;background:{{typeColor . | css}};color:#ffffff;font-size:13px;font-weight:bold;text-transform:uppercase;">{{.}}</span>{{end}}</div>
</td></tr>
<tr><td style="padding:8px 24px 0;">
  <h2 style="margin:0 0 8px;font-size:20px;line-height:1.3;color:#b91c1c;">{{.Writeup.Headline}}</h2>
  <p style="margin:0 0 16px;font-size:16px;line-height:1.55;">{{.Writeup.Intro}}</p>
</td></tr>
<tr><td style="padding:0 24px 16px;">
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f8fafc;border:1px solid #e2e8f0;border-radius:12px;font-size:14px;">
    <tr><td colspan="2" style="padding:12px 16px 4px;font-weight:bold;text-transform:uppercase;letter-spacing:1px;font-size:12px;color:#475569;">Fact file</td></tr>
    <tr><td style="padding:4px 16px;color:#475569;width:110px;">Type</td><td style="padding:4px 16px;">{{.TypeList}}</td></tr>
    <tr><td style="padding:4px 16px;color:#475569;">Height</td><td style="padding:4px 16px;">{{.Height}}</td></tr>
    <tr><td style="padding:4px 16px;color:#475569;">Weight</td><td style="padding:4px 16px;">{{.Weight}}</td></tr>
    <tr><td style="padding:4px 16px;color:#475569;">Abilities</td><td style="padding:4px 16px;">{{.AbilityList}}</td></tr>
    {{- with .Facts.Habitat}}
    <tr><td style="padding:4px 16px;color:#475569;">Habitat</td><td style="padding:4px 16px;text-transform:capitalize;">{{.}}</td></tr>
    {{- end}}
    {{- with .Facts.Generation}}
    <tr><td style="padding:4px 16px 12px;color:#475569;">Introduced</td><td style="padding:4px 16px 12px;">{{.}}</td></tr>
    {{- end}}
  </table>
</td></tr>
<tr><td style="padding:0 24px 16px;">
  <div style="font-weight:bold;text-transform:uppercase;letter-spacing:1px;font-size:12px;color:#475569;margin-bottom:8px;">Base stats</div>
  <table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="font-size:14px;">
    {{- range .Stats}}
    <tr>
      <td style="padding:3px 0;width:72px;color:#475569;">{{.Label}}</td>
      <td style="padding:3px 8px;width:36px;text-align:right;font-weight:bold;">{{.Value}}</td>
      <td style="padding:3px 0;"><div style="background:#e2e8f0;border-radius:6px;height:10px;"><div style="background:#f59e0b;border-radius:6px;height:10px;width:{{.Percent}}%;"></div></div></td>
    </tr>
    {{- end}}
    <tr><td style="padding:6px 0 0;color:#475569;">Total</td><td style="padding:6px 8px 0;text-align:right;font-weight:bold;">{{.Facts.StatTotal}}</td><td></td></tr>
  </table>
</td></tr>
<tr><td style="padding:0 24px 16px;">
  <div style="font-weight:bold;text-transform:uppercase;letter-spacing:1px;font-size:12px;color:#475569;margin-bottom:8px;">Fun facts</div>
  <ul style="margin:0;padding-left:20px;font-size:15px;line-height:1.5;">
    {{- range .Writeup.FunFacts}}
    <li style="margin-bottom:6px;">{{.}}</li>
    {{- end}}
  </ul>
</td></tr>
{{- with .Writeup.BattleTip}}
<tr><td style="padding:0 24px 16px;">
  <div style="background:#fef3c7;border-left:4px solid #f59e0b;border-radius:8px;padding:12px 16px;font-size:15px;line-height:1.5;"><strong>Battle tip:</strong> {{.}}</div>
</td></tr>
{{- end}}
{{- with .PokedexEntry}}
<tr><td style="padding:0 24px 16px;">
  <div style="font-weight:bold;text-transform:uppercase;letter-spacing:1px;font-size:12px;color:#475569;margin-bottom:8px;">From the Pokédex</div>
  <blockquote style="margin:0;padding:12px 16px;background:#0c4a6e;color:#e0f2fe;border-radius:12px;font-family:'Courier New',monospace;font-size:14px;line-height:1.5;">{{.}}</blockquote>
</td></tr>
{{- end}}
<tr><td align="center" style="padding:8px 24px 24px;">
  <a href="{{.Facts.PageURL}}" style="display:inline-block;background:#fbbf24;color:#0f172a;text-decoration:none;font-weight:bold;padding:12px 24px;border-radius:12px;">See {{.Facts.Name}} on PokeDB</a>
</td></tr>
<tr><td style="padding:16px 24px;background:#f8fafc;font-size:12px;line-height:1.5;color:#64748b;">
  Fun facts and tips are written by a small AI model from PokeDB's data; the fact file and stats come straight from the data.<br>
  You're getting this because you subscribed to <a href="{{.HomeURL}}" style="color:#64748b;">PokeDB</a>'s Pokémon of the Week.
  <a href="{{.UnsubscribeURL}}" style="color:#64748b;">Unsubscribe</a>
</td></tr>
</table>
</td></tr>
</table>
</body>
</html>
`

var (
	issueText = texttemplate.Must(texttemplate.New("issue.txt").Parse(issueTextTemplate))
	issueHTML = htmltemplate.Must(htmltemplate.New("issue.html").Funcs(htmltemplate.FuncMap{
		"typeColor": typeColor,
		// Colours come from typeColors, never from data, so they are safe CSS.
		"css": func(s string) htmltemplate.CSS { return htmltemplate.CSS(s) },
	}).Parse(issueHTMLTemplate))
)

func renderIssue(v issueView) (text, html string, err error) {
	var t, h bytes.Buffer
	if err := issueText.Execute(&t, v); err != nil {
		return "", "", fmt.Errorf("newsletter: render text: %w", err)
	}
	if err := issueHTML.Execute(&h, v); err != nil {
		return "", "", fmt.Errorf("newsletter: render html: %w", err)
	}
	return t.String(), h.String(), nil
}
