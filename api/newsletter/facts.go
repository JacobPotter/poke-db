package newsletter

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/JacobPotter/poke-db/api/models"
	"gorm.io/gorm"
)

// --- Config: picking limits and the no-candidates error ---

// recentIssues is how many past issues' Pokémon are skipped when picking.
const recentIssues = 52

// maxPromptFlavorTexts caps the Pokédex entries given to the model.
const maxPromptFlavorTexts = 5

// ErrNoCandidates means no species has the details an issue needs. Run the
// dispatcher's Pokémon sync to fill them in.
var ErrNoCandidates = errors.New("newsletter: no Pokémon with synced details to pick from")

// --- Logic: the facts an issue may state ---

// Facts is everything the email states as fact. It all comes from our
// database; the model only writes prose around it.
type Facts struct {
	PromptFacts
	SpeciesID  uint   `json:"species_id"`
	Slug       string `json:"slug"`
	ArtworkURL string `json:"artwork_url,omitempty"`
	PageURL    string `json:"page_url"`
}

// PromptFacts are the facts the model sees: no IDs or URLs to repeat.
type PromptFacts struct {
	Name        string           `json:"name"`
	Genus       string           `json:"category"`
	Generation  string           `json:"introduced_in,omitempty"`
	Habitat     string           `json:"habitat,omitempty"`
	Legendary   bool             `json:"legendary,omitempty"`
	Mythical    bool             `json:"mythical,omitempty"`
	Baby        bool             `json:"baby,omitempty"`
	Types       []string         `json:"types"`
	HeightM     float64          `json:"height_m"`
	WeightKg    float64          `json:"weight_kg"`
	BaseStats   models.BaseStats `json:"base_stats"`
	StatTotal   int              `json:"base_stat_total"`
	Abilities   []Ability        `json:"abilities"`
	FlavorTexts []string         `json:"pokedex_entries"`
}

// Ability is one of the Pokémon's abilities.
type Ability struct {
	Name   string `json:"name"`
	Hidden bool   `json:"hidden,omitempty"`
}

// --- Logic: pick a Pokémon and load its facts ---

// pickSpecies returns a random species that has synced details and wasn't in
// one of the last recentIssues issues.
func pickSpecies(ctx context.Context, db *gorm.DB) (uint, error) {
	recent := db.Model(&models.NewsletterIssue{}).
		Select("pokemon_species_id").Order("week_start DESC").Limit(recentIssues)
	var ids []uint
	err := db.WithContext(ctx).Model(&models.PokemonSpecies{}).
		Where("genus <> '' AND cardinality(flavor_texts) > 0").
		Where("id NOT IN (?)", recent).
		Where("EXISTS (SELECT 1 FROM pokemons p WHERE p.pokemon_species_id = pokemon_species.id)").
		Order("random()").Limit(1).Pluck("id", &ids).Error
	if err != nil {
		return 0, fmt.Errorf("newsletter: pick species: %w", err)
	}
	if len(ids) == 0 {
		return 0, ErrNoCandidates
	}
	return ids[0], nil
}

// loadFacts reads a species and its default variety.
func (s *Service) loadFacts(ctx context.Context, speciesID uint) (Facts, error) {
	var species models.PokemonSpecies
	err := s.db.WithContext(ctx).
		Preload("Varieties", func(db *gorm.DB) *gorm.DB { return db.Order("is_default DESC, id ASC") }).
		Preload("Varieties.PrimaryType").
		Preload("Varieties.SecondaryType").
		Preload("Varieties.Abilities", func(db *gorm.DB) *gorm.DB { return db.Order("slot ASC") }).
		First(&species, speciesID).Error
	if err != nil {
		return Facts{}, fmt.Errorf("newsletter: load species %d: %w", speciesID, err)
	}
	if len(species.Varieties) == 0 {
		return Facts{}, fmt.Errorf("newsletter: species %d has no varieties", speciesID)
	}
	variety := species.Varieties[0]

	facts := Facts{
		PromptFacts: PromptFacts{
			Name:       displayName(species.Name),
			Genus:      species.Genus,
			Generation: generationName(species.Generation),
			Habitat:    habitatName(species.Habitat),
			Legendary:  species.IsLegendary,
			Mythical:   species.IsMythical,
			Baby:       species.IsBaby,
			// PokeAPI stores height in decimetres and weight in hectograms.
			HeightM:   round1(float64(variety.Height) / 10),
			WeightKg:  round1(float64(variety.Weight) / 10),
			BaseStats: variety.BaseStats,
			StatTotal: variety.BaseStats.Total(),
		},
		SpeciesID:  species.ID,
		Slug:       species.Name,
		ArtworkURL: s.absoluteURL(firstNonEmpty(variety.ArtworkUrl, variety.SpriteUrl)),
		PageURL:    s.pokemonPageURL(species),
	}
	for _, t := range []*models.MoveType{variety.PrimaryType, variety.SecondaryType} {
		if t != nil {
			facts.Types = append(facts.Types, t.Name)
		}
	}
	for _, a := range variety.Abilities {
		facts.Abilities = append(facts.Abilities, Ability{Name: titleWords(a.Name), Hidden: a.IsHidden})
	}
	facts.FlavorTexts = species.FlavorTexts[:min(len(species.FlavorTexts), maxPromptFlavorTexts)]
	return facts, nil
}

// --- Helpers: URLs ---

// absoluteURL resolves asset paths such as /api/v1/assets/... against the
// public site; email clients need absolute image URLs.
func (s *Service) absoluteURL(ref string) string {
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	return s.baseURL.ResolveReference(u).String()
}

// pokemonPageURL links to the species' stats page on the public site, the
// target of the email's "See <name> on PokeDB" button.
func (s *Service) pokemonPageURL(species models.PokemonSpecies) string {
	u := *s.baseURL
	u.Path += "/pokemon/stats"
	u.RawQuery = url.Values{
		"pokemonName": {species.Name},
		"pokemonId":   {fmt.Sprint(species.ID)},
	}.Encode()
	return u.String()
}

// --- Helpers: dates and display formatting ---

// WeekStart returns the Monday 00:00 UTC that starts t's week.
func WeekStart(t time.Time) time.Time {
	t = t.UTC()
	daysSinceMonday := (int(t.Weekday()) + 6) % 7
	return time.Date(t.Year(), t.Month(), t.Day()-daysSinceMonday, 0, 0, 0, 0, time.UTC)
}

// displayName turns a PokeAPI slug into a name: "ho-oh" -> "Ho-Oh".
func displayName(slug string) string {
	parts := strings.Split(slug, "-")
	for i, p := range parts {
		parts[i] = capitalize(p)
	}
	return strings.Join(parts, "-")
}

// titleWords turns "solar-power" into "Solar Power".
func titleWords(slug string) string {
	parts := strings.Split(slug, "-")
	for i, p := range parts {
		parts[i] = capitalize(p)
	}
	return strings.Join(parts, " ")
}

// capitalize upper-cases the first letter of a lower-case ASCII PokeAPI slug
// part. The standard library's strings.Title is deprecated.
func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// habitatName turns a PokeAPI habitat slug into words: "rough-terrain" ->
// "rough terrain", and "waters-edge" -> "water's edge".
func habitatName(slug string) string {
	if slug == "waters-edge" {
		return "water's edge"
	}
	return strings.ReplaceAll(slug, "-", " ")
}

// generationName turns "generation-iv" into "Generation IV".
func generationName(slug string) string {
	numeral, ok := strings.CutPrefix(slug, "generation-")
	if !ok {
		return titleWords(slug)
	}
	return "Generation " + strings.ToUpper(numeral)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
