package refresh

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/pokeapi-go/structs"
	"github.com/stretchr/testify/require"
)

func TestNormalizeFlavorText(t *testing.T) {
	for in, want := range map[string]string{
		"A strange seed was\nplanted on its\nback at birth.\fThe plant sprouts": "A strange seed was planted on its back at birth. The plant sprouts",
		"It can go for days\nwith­\nout eating.":                                "It can go for days without eating.",
		"Its Poké­Ball-\nshaped body":                                           "Its PokéBall-shaped body",
		"  spaced   out  ":                                                      "spaced out",
	} {
		require.Equal(t, want, normalizeFlavorText(in), "input %q", in)
	}
}

func TestEnglishFlavorTextsAreNewestFirstDistinctAndCapped(t *testing.T) {
	species := NewMockPokeAPIClient().pokemonSpecies[0]
	require.Equal(t, []string{
		"It carries a seed on its back right from birth. As it grows older, the seed also grows larger.",
		"A strange seed was planted on its back at birth. The plant sprouts and grows with this POKéMON.",
	}, englishFlavorTexts(species), "the red and blue entries differ only by line breaks")

	var many structs.PokemonSpecies
	entries := make([]map[string]any, 0, 15)
	for i := range 15 {
		entries = append(entries, map[string]any{
			"flavor_text": fmt.Sprintf("Entry %d.", i),
			"language":    map[string]string{"name": "en"},
		})
	}
	raw, err := json.Marshal(map[string]any{"flavor_text_entries": entries})
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &many))
	texts := englishFlavorTexts(many)
	require.Len(t, texts, maxFlavorTexts)
	require.Equal(t, "Entry 14.", texts[0])
}

func TestEnglishGenusSkipsOtherLanguages(t *testing.T) {
	require.Equal(t, "Seed Pokémon", englishGenus(NewMockPokeAPIClient().pokemonSpecies[0]))
	require.Empty(t, englishGenus(structs.PokemonSpecies{}))
}

func TestBaseStatsAndAbilities(t *testing.T) {
	bulbasaur := NewMockPokeAPIClient().pokemon[0]
	stats := baseStats(bulbasaur)
	require.Equal(t, models.BaseStats{HP: 45, Attack: 49, Defense: 49, SpecialAttack: 65, SpecialDefense: 65, Speed: 45}, stats)
	require.Equal(t, 318, stats.Total())
	require.Equal(t, []models.PokemonAbility{
		{PokemonID: 1, Slot: 1, Name: "overgrow"},
		{PokemonID: 1, Slot: 3, Name: "chlorophyll", IsHidden: true},
	}, pokemonAbilities(bulbasaur))
}
