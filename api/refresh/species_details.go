package refresh

import (
	"slices"
	"strings"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/pokeapi-go/structs"
)

// maxFlavorTexts caps the Pokédex entries kept per species. Most species
// repeat a handful of entries across dozens of games.
const maxFlavorTexts = 10

// englishGenus returns the species' English category, e.g. "Seed Pokémon".
func englishGenus(species structs.PokemonSpecies) string {
	for _, genus := range species.Genera {
		if genus.Language.Name == "en" {
			return strings.TrimSpace(genus.Genus)
		}
	}
	return ""
}

// englishFlavorTexts returns distinct English Pokédex entries, newest game
// first. PokeAPI lists entries oldest first and keeps the games' hard line
// breaks, form feeds and soft hyphens.
func englishFlavorTexts(species structs.PokemonSpecies) []string {
	seen := make(map[string]bool)
	var texts []string
	for _, entry := range slices.Backward(species.FlavorTextEntries) {
		if len(texts) == maxFlavorTexts {
			break
		}
		if entry.Language.Name != "en" {
			continue
		}
		text := normalizeFlavorText(entry.FlavorText)
		key := strings.ToLower(text)
		if text == "" || seen[key] {
			continue
		}
		seen[key] = true
		texts = append(texts, text)
	}
	return texts
}

// normalizeFlavorText joins a game's hard-wrapped text into one line.
func normalizeFlavorText(text string) string {
	text = strings.NewReplacer(
		"­\n", "", // soft hyphen at a line break joins the word
		"­", "",
		"-\n", "-",
		"\f", " ",
		"\n", " ",
		"\r", " ",
	).Replace(text)
	return strings.Join(strings.Fields(text), " ")
}

// baseStats maps PokeAPI's stat list onto the six base stats.
func baseStats(pokemon structs.Pokemon) models.BaseStats {
	var stats models.BaseStats
	for _, stat := range pokemon.Stats {
		switch stat.Stat.Name {
		case "hp":
			stats.HP = stat.BaseStat
		case "attack":
			stats.Attack = stat.BaseStat
		case "defense":
			stats.Defense = stat.BaseStat
		case "special-attack":
			stats.SpecialAttack = stat.BaseStat
		case "special-defense":
			stats.SpecialDefense = stat.BaseStat
		case "speed":
			stats.Speed = stat.BaseStat
		}
	}
	return stats
}

// pokemonAbilities returns the variety's ability slots.
func pokemonAbilities(pokemon structs.Pokemon) []models.PokemonAbility {
	abilities := make([]models.PokemonAbility, 0, len(pokemon.Abilities))
	for _, ability := range pokemon.Abilities {
		if ability.Ability.Name == "" {
			continue
		}
		abilities = append(abilities, models.PokemonAbility{
			PokemonID: uint(pokemon.ID),
			Slot:      ability.Slot,
			Name:      ability.Ability.Name,
			IsHidden:  ability.IsHidden,
		})
	}
	return abilities
}
