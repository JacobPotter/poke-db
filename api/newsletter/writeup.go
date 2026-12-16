package newsletter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Writer produces JSON that matches a schema. Every llm.Provider implements
// it; tests use a fake.
type Writer interface {
	ChatJSON(ctx context.Context, system, user string, schema json.RawMessage, out any) error
}

// --- Config: write-up shape, limits, schema and prompts ---

// Writeup is the prose the model adds around the facts.
type Writeup struct {
	Headline  string   `json:"headline"`
	Intro     string   `json:"intro"`
	FunFacts  []string `json:"fun_facts"`
	BattleTip string   `json:"battle_tip"`
}

const (
	maxHeadline = 90
	maxIntro    = 600
	maxFunFact  = 280
	maxTip      = 400
	funFacts    = 3
	// writeAttempts covers a model that returns valid JSON with unusable text.
	writeAttempts = 3
)

// writeupSchema sticks to the JSON Schema subset that Ollama, Claude and
// Gemini all enforce: Claude needs additionalProperties false and doesn't
// support array length limits, so clean checks the fun fact count instead.
var writeupSchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "headline": {"type": "string"},
    "intro": {"type": "string"},
    "fun_facts": {"type": "array", "items": {"type": "string"}},
    "battle_tip": {"type": "string"}
  },
  "required": ["headline", "intro", "fun_facts", "battle_tip"],
  "additionalProperties": false
}`)

const systemPrompt = `You write a short, cheerful "Pokémon of the Week" email for Pokémon fans of all ages.
Use ONLY the facts you are given. Never invent moves, evolutions, locations, games, numbers, speeds, temperatures,
powers or behaviour that are not in the facts. If a detail isn't in the facts, leave it out.
Plain text only: no markdown, emoji or HTML.`

const userPromptFormat = `Facts about this week's Pokémon:
%s

Write JSON with:
- "headline": one catchy line under 70 characters that includes the name %s.
- "intro": 2 or 3 sentences introducing %s using only its category and the Pokédex entries above.
- "fun_facts": exactly 3 items. Rewrite each of these facts as one lively sentence, in this order, keeping every
  name and number exactly as written and adding nothing new:
%s
- "battle_tip": 1 or 2 sentences of advice based only on its types, base stats and abilities above.`

// --- Logic: ask the model, then check its answer against the facts ---

// write asks the model for a write-up and checks it, retrying when the model
// returns something unusable.
func write(ctx context.Context, w Writer, facts Facts) (Writeup, error) {
	factsJSON, err := json.MarshalIndent(facts.PromptFacts, "", "  ")
	if err != nil {
		return Writeup{}, fmt.Errorf("newsletter: encode facts: %w", err)
	}
	seeds := factSeeds(facts)
	var seedList strings.Builder
	for i, seed := range seeds {
		fmt.Fprintf(&seedList, "  %d. %s\n", i+1, seed)
	}
	user := fmt.Sprintf(userPromptFormat, factsJSON, facts.Name, facts.Name, strings.TrimRight(seedList.String(), "\n"))
	known := knownNumbers(string(factsJSON) + " " + strings.Join(seeds, " "))

	var errs []error
	for range writeAttempts {
		var out Writeup
		if err := w.ChatJSON(ctx, systemPrompt, user, writeupSchema, &out); err != nil {
			return Writeup{}, fmt.Errorf("newsletter: write fact sheet: %w", err)
		}
		cleaned, err := out.clean(facts.Name, seeds, known)
		if err == nil {
			return cleaned, nil
		}
		errs = append(errs, err)
		if ctx.Err() != nil {
			break
		}
	}
	return Writeup{}, fmt.Errorf("newsletter: model gave no usable fact sheet: %w", errors.Join(errs...))
}

// factSeeds are true statements built straight from the data. The model only
// rewords them, and each one stands in for a fun fact the model got wrong.
func factSeeds(f Facts) []string {
	seeds := []string{fmt.Sprintf("%s stands %s m tall and weighs %s kg.",
		f.Name, formatNumber(f.HeightM), formatNumber(f.WeightKg))}

	stats := issueView{Facts: f}.Stats()
	best := stats[0]
	for _, s := range stats[1:] {
		if s.Value > best.Value {
			best = s
		}
	}
	if best.Value > 0 {
		seeds = append(seeds, fmt.Sprintf("Its highest base stat is %s at %d, out of a base stat total of %d.",
			best.Label, best.Value, f.StatTotal))
	}

	var hidden string
	for _, a := range f.Abilities {
		if a.Hidden {
			hidden = a.Name
		}
	}
	switch {
	case f.Habitat == "rare" && f.Generation != "":
		// PokeAPI's "rare" habitat marks Pokémon too rare to say where they live.
		seeds = append(seeds, fmt.Sprintf("It is so rare that its habitat is a mystery, and it was introduced in %s.", f.Generation))
	case f.Habitat != "" && f.Generation != "":
		seeds = append(seeds, fmt.Sprintf("It lives in %s habitats and was introduced in %s.", f.Habitat, f.Generation))
	case hidden != "":
		seeds = append(seeds, fmt.Sprintf("Its hidden ability is %s.", hidden))
	case f.Generation != "":
		seeds = append(seeds, fmt.Sprintf("It was introduced in %s.", f.Generation))
	}
	if len(seeds) < funFacts && hidden != "" && !strings.Contains(seeds[len(seeds)-1], hidden) {
		seeds = append(seeds, fmt.Sprintf("Its hidden ability is %s.", hidden))
	}
	if len(seeds) < funFacts && len(f.Types) > 0 {
		seeds = append(seeds, fmt.Sprintf("It is a %s type.", strings.Join(f.Types, "/")))
	}
	return seeds
}

// clean trims and caps each field and rejects a write-up missing its body.
// Fun facts that cite numbers not in the data are replaced by their seed; a
// tip that does so is dropped; an intro that does so is rejected.
func (w Writeup) clean(name string, seeds []string, known map[string]bool) (Writeup, error) {
	out := Writeup{
		Headline:  tidy(w.Headline, maxHeadline),
		Intro:     tidy(w.Intro, maxIntro),
		BattleTip: tidy(w.BattleTip, maxTip),
	}
	if out.Intro == "" {
		return Writeup{}, errors.New("empty intro")
	}
	if n, ok := unknownNumber(out.Intro, known); ok {
		return Writeup{}, fmt.Errorf("intro cites %s, which isn't in the facts", n)
	}
	if _, ok := unknownNumber(out.Headline, known); ok || out.Headline == "" {
		out.Headline = "Meet " + name + "!"
	}
	if _, ok := unknownNumber(out.BattleTip, known); ok {
		out.BattleTip = ""
	}
	for i := range min(funFacts, max(len(seeds), len(w.FunFacts))) {
		var fact string
		if i < len(w.FunFacts) {
			fact = tidy(w.FunFacts[i], maxFunFact)
		}
		if _, ok := unknownNumber(fact, known); ok || fact == "" {
			if i >= len(seeds) {
				continue
			}
			fact = seeds[i]
		}
		out.FunFacts = append(out.FunFacts, fact)
	}
	if len(out.FunFacts) == 0 {
		return Writeup{}, errors.New("no fun facts")
	}
	return out, nil
}

// --- Helpers: number matching and text cleanup ---

var (
	numberPattern   = regexp.MustCompile(`\d+(?:\.\d+)?`)
	thousandsCommas = regexp.MustCompile(`(\d),(\d{3})\b`)
)

func numbersIn(s string) []string {
	return numberPattern.FindAllString(thousandsCommas.ReplaceAllString(s, "$1$2"), -1)
}

// knownNumbers collects every number in the facts, normalized.
func knownNumbers(s string) map[string]bool {
	known := map[string]bool{}
	for _, n := range numbersIn(s) {
		known[normalizeNumber(n)] = true
	}
	return known
}

// unknownNumber returns the first number in s that isn't in known.
func unknownNumber(s string, known map[string]bool) (string, bool) {
	for _, n := range numbersIn(s) {
		if !known[normalizeNumber(n)] {
			return n, true
		}
	}
	return "", false
}

func normalizeNumber(n string) string {
	f, err := strconv.ParseFloat(n, 64)
	if err != nil {
		return n
	}
	return formatNumber(f)
}

func formatNumber(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// tidy removes markdown, emoji and control characters, collapses whitespace
// and cuts s to at most limit bytes at a word boundary.
func tidy(s string, limit int) string {
	s = strings.NewReplacer("**", "", "__", "", "`", "", "#", "").Replace(s)
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r):
			return ' '
		case unicode.Is(unicode.So, r), unicode.Is(unicode.Sk, r), unicode.In(r, unicode.Variation_Selector),
			r == '‍':
			// Emoji and their modifiers.
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimLeft(s, "-*• ")
	if len(s) <= limit {
		return s
	}
	cut := strings.LastIndexByte(s[:limit], ' ')
	if cut <= 0 {
		cut = limit
	}
	// Don't split a multi-byte rune.
	for cut > 0 && !utf8Start(s[cut]) {
		cut--
	}
	return strings.TrimRight(s[:cut], " ,;:-") + "…"
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }
