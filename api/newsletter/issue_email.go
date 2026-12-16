package newsletter

import (
	"bytes"
	"fmt"
	"strings"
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

func renderIssue(v issueView) (text, html string, err error) {
	var t, h bytes.Buffer
	if err := issueText.Execute(&t, v); err != nil {
		return "", "", fmt.Errorf("newsletter: render text: %w", err)
	}
	if err := issueHTML.ExecuteTemplate(&h, "layout", v); err != nil {
		return "", "", fmt.Errorf("newsletter: render html: %w", err)
	}
	return t.String(), h.String(), nil
}
