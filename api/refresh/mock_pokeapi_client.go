package refresh

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/JacobPotter/pokeapi-go/structs"
)

// MockPokeAPIClient returns deterministic test data for all PokeAPIClient methods.
// It is used in unit tests to avoid requiring a live internet connection.
type MockPokeAPIClient struct {
	types             []structs.Type
	items             []structs.Item
	regions           []structs.Region
	locations         []structs.Location
	pokemonSpecies    []structs.PokemonSpecies
	pokemon           []structs.Pokemon
	moves             []structs.Move
	evolutionTriggers []structs.EvolutionTrigger
	evolutionChains   []structs.EvolutionChain
}

// NewMockPokeAPIClient returns a fully populated mock client with consistent
// cross-references (types, items, regions, locations, pokemon, moves, and
// evolution chains all reference each other correctly).
func NewMockPokeAPIClient() *MockPokeAPIClient {
	return &MockPokeAPIClient{
		types:             mockTypes(),
		items:             mockItems(),
		regions:           mockRegions(),
		locations:         mockLocations(),
		pokemonSpecies:    withDetails(mockPokemonSpecies(), func(s structs.PokemonSpecies) string { return s.Name }, mockSpeciesDetails),
		pokemon:           withDetails(mockPokemon(), func(p structs.Pokemon) string { return p.Name }, mockPokemonDetails),
		moves:             mockMoves(),
		evolutionTriggers: mockEvolutionTriggers(),
		evolutionChains:   mockEvolutionChains(),
	}
}

func (m *MockPokeAPIClient) Resource(endpoint string, offset, limit int) (structs.Resource, error) {
	var results []structs.Result

	switch endpoint {
	case "type":
		for _, t := range m.types {
			results = append(results, structs.Result{Name: t.Name, URL: "https://pokeapi.co/api/v2/type/" + t.Name})
		}
	case "item":
		for _, it := range m.items {
			results = append(results, structs.Result{Name: it.Name, URL: "https://pokeapi.co/api/v2/item/" + it.Name})
		}
	case "region":
		for _, r := range m.regions {
			results = append(results, structs.Result{Name: r.Name, URL: "https://pokeapi.co/api/v2/region/" + r.Name})
		}
	case "pokemon-species":
		for _, s := range m.pokemonSpecies {
			results = append(results, structs.Result{Name: s.Name, URL: "https://pokeapi.co/api/v2/pokemon-species/" + s.Name})
		}
	case "move":
		for _, mv := range m.moves {
			results = append(results, structs.Result{Name: mv.Name, URL: "https://pokeapi.co/api/v2/move/" + mv.Name})
		}
	case "evolution-trigger":
		for _, t := range m.evolutionTriggers {
			results = append(results, structs.Result{Name: t.Name, URL: "https://pokeapi.co/api/v2/evolution-trigger/" + t.Name})
		}
	case "evolution-chain":
		for _, c := range m.evolutionChains {
			id := strconv.Itoa(c.ID)
			// Evolution-chain resource URLs expose the ID in their final path segment.
			results = append(results, structs.Result{
				Name: "chain-" + id,
				URL:  "https://pokeapi.co/api/v2/evolution-chain/" + id + "/",
			})
		}
	}

	// Apply offset and limit
	if offset > len(results) {
		results = nil
	} else {
		results = results[offset:]
		if limit > 0 && limit < len(results) {
			results = results[:limit]
		}
	}

	return structs.Resource{
		Count:   len(results),
		Results: results,
	}, nil
}

func (m *MockPokeAPIClient) PokemonSpecies(name string) (structs.PokemonSpecies, error) {
	for _, s := range m.pokemonSpecies {
		if s.Name == name {
			return s, nil
		}
	}
	return structs.PokemonSpecies{}, nil
}

func (m *MockPokeAPIClient) Pokemon(name string) (structs.Pokemon, error) {
	for _, p := range m.pokemon {
		if p.Name == name {
			return p, nil
		}
	}
	return structs.Pokemon{}, nil
}

func (m *MockPokeAPIClient) Type(name string) (structs.Type, error) {
	for _, t := range m.types {
		if t.Name == name {
			return t, nil
		}
	}
	return structs.Type{}, nil
}

func (m *MockPokeAPIClient) Item(name string) (structs.Item, error) {
	for _, it := range m.items {
		if it.Name == name {
			return it, nil
		}
	}
	return structs.Item{}, nil
}

func (m *MockPokeAPIClient) Region(name string) (structs.Region, error) {
	for _, r := range m.regions {
		if r.Name == name {
			return r, nil
		}
	}
	return structs.Region{}, nil
}

func (m *MockPokeAPIClient) Location(name string) (structs.Location, error) {
	for _, l := range m.locations {
		if l.Name == name {
			return l, nil
		}
	}
	return structs.Location{}, nil
}

func (m *MockPokeAPIClient) Move(name string) (structs.Move, error) {
	for _, mv := range m.moves {
		if mv.Name == name {
			return mv, nil
		}
	}
	return structs.Move{}, nil
}

func (m *MockPokeAPIClient) EvolutionTrigger(name string) (structs.EvolutionTrigger, error) {
	for _, t := range m.evolutionTriggers {
		if t.Name == name {
			return t, nil
		}
	}
	return structs.EvolutionTrigger{}, nil
}

func (m *MockPokeAPIClient) EvolutionChain(id string) (structs.EvolutionChain, error) {
	chainID, err := strconv.Atoi(id)
	if err != nil {
		return structs.EvolutionChain{}, fmt.Errorf("mock: invalid evolution chain id %q: %w", id, err)
	}
	for _, c := range m.evolutionChains {
		if c.ID == chainID {
			return c, nil
		}
	}
	return structs.EvolutionChain{}, nil
}

// --- Mock Data ---

// withDetails merges a JSON fragment into each fixture that has one, which is
// far shorter than spelling out pokeapi-go's anonymous struct types.
func withDetails[T any](fixtures []T, name func(T) string, details map[string]string) []T {
	for i := range fixtures {
		fragment, ok := details[name(fixtures[i])]
		if !ok {
			continue
		}
		if err := json.Unmarshal([]byte(fragment), &fixtures[i]); err != nil {
			panic(fmt.Sprintf("mock: bad details for %q: %v", name(fixtures[i]), err))
		}
	}
	return fixtures
}

// mockSpeciesDetails mirror PokeAPI's shape, including an untranslated genus,
// a duplicate entry and the games' hard line breaks.
var mockSpeciesDetails = map[string]string{
	"bulbasaur": `{
		"genera": [{"genus": "たねポケモン", "language": {"name": "ja"}}, {"genus": "Seed Pokémon", "language": {"name": "en"}}],
		"generation": {"name": "generation-i"},
		"habitat": {"name": "grassland"},
		"flavor_text_entries": [
			{"flavor_text": "A strange seed was\nplanted on its\nback at birth.\fThe plant sprouts\nand grows with\nthis POKéMON.", "language": {"name": "en"}, "version": {"name": "red"}},
			{"flavor_text": "Une graine étrange.", "language": {"name": "fr"}, "version": {"name": "x"}},
			{"flavor_text": "A strange seed was planted on its back at birth. The plant sprouts and grows with this POKéMON.", "language": {"name": "en"}, "version": {"name": "blue"}},
			{"flavor_text": "It carries a seed on its back right from birth. As it grows older, the seed also grows larger.", "language": {"name": "en"}, "version": {"name": "shield"}}
		]
	}`,
	"ivysaur": `{
		"genera": [{"genus": "Seed Pokémon", "language": {"name": "en"}}],
		"generation": {"name": "generation-i"},
		"habitat": {"name": "grassland"},
		"flavor_text_entries": [{"flavor_text": "When the bulb on its back grows large, it appears to lose the ability to stand on its hind legs.", "language": {"name": "en"}, "version": {"name": "red"}}]
	}`,
	"venusaur": `{
		"genera": [{"genus": "Seed Pokémon", "language": {"name": "en"}}],
		"generation": {"name": "generation-i"},
		"habitat": {"name": "grassland"},
		"flavor_text_entries": [{"flavor_text": "The plant blooms when it is absorbing solar energy.", "language": {"name": "en"}, "version": {"name": "red"}}]
	}`,
	"charmander": `{
		"genera": [{"genus": "Lizard Pokémon", "language": {"name": "en"}}],
		"generation": {"name": "generation-i"},
		"habitat": {"name": "mountain"},
		"flavor_text_entries": [{"flavor_text": "Obviously prefers hot places. When it rains, steam is said to spout from the tip of its tail.", "language": {"name": "en"}, "version": {"name": "red"}}]
	}`,
}

func mockStats(hp, attack, defense, specialAttack, specialDefense, speed int) string {
	return fmt.Sprintf(`"stats": [
		{"base_stat": %d, "stat": {"name": "hp"}},
		{"base_stat": %d, "stat": {"name": "attack"}},
		{"base_stat": %d, "stat": {"name": "defense"}},
		{"base_stat": %d, "stat": {"name": "special-attack"}},
		{"base_stat": %d, "stat": {"name": "special-defense"}},
		{"base_stat": %d, "stat": {"name": "speed"}}
	]`, hp, attack, defense, specialAttack, specialDefense, speed)
}

const mockGrassAbilities = `"abilities": [
	{"ability": {"name": "overgrow"}, "is_hidden": false, "slot": 1},
	{"ability": {"name": "chlorophyll"}, "is_hidden": true, "slot": 3}
]`

var mockPokemonDetails = map[string]string{
	"bulbasaur": "{" + mockStats(45, 49, 49, 65, 65, 45) + "," + mockGrassAbilities + "}",
	"ivysaur":   "{" + mockStats(60, 62, 63, 80, 80, 60) + "," + mockGrassAbilities + "}",
	"venusaur":  "{" + mockStats(80, 82, 83, 100, 100, 80) + "," + mockGrassAbilities + "}",
	"charmander": "{" + mockStats(39, 52, 43, 60, 50, 65) + `, "abilities": [
		{"ability": {"name": "blaze"}, "is_hidden": false, "slot": 1},
		{"ability": {"name": "solar-power"}, "is_hidden": true, "slot": 3}
	]}`,
}

func mockTypes() []structs.Type {
	return []structs.Type{
		{
			ID:   12,
			Name: "grass",
			Sprites: structs.Sprites{
				GenerationViii: struct {
					BrilliantDiamondAndShiningPearl struct {
						NameIcon string `json:"name_icon"`
					} `json:"brilliant-diamond-and-shining-pearl"`
					LegendsArceus struct {
						NameIcon string `json:"name_icon"`
					} `json:"legends-arceus"`
					SwordShield struct {
						NameIcon string `json:"name_icon"`
					} `json:"sword-shield"`
				}{
					LegendsArceus: struct {
						NameIcon string `json:"name_icon"`
					}{NameIcon: "https://example.com/grass.png"},
				},
			},
			DamageRelations: struct {
				DoubleDamageFrom []struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"double_damage_from"`
				DoubleDamageTo []interface{} `json:"double_damage_to"`
				HalfDamageFrom []interface{} `json:"half_damage_from"`
				HalfDamageTo   []struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"half_damage_to"`
				NoDamageFrom []struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"no_damage_from"`
				NoDamageTo []struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"no_damage_to"`
			}{
				DoubleDamageTo: []interface{}{
					map[string]interface{}{"name": "water", "url": "https://pokeapi.co/api/v2/type/11/"},
					map[string]interface{}{"name": "rock", "url": "https://pokeapi.co/api/v2/type/6/"},
				},
				HalfDamageTo: []struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{
					{Name: "fire", URL: "https://pokeapi.co/api/v2/type/10/"},
					{Name: "poison", URL: "https://pokeapi.co/api/v2/type/4/"},
				},
				DoubleDamageFrom: []struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{
					{Name: "fire", URL: "https://pokeapi.co/api/v2/type/10/"},
					{Name: "poison", URL: "https://pokeapi.co/api/v2/type/4/"},
				},
				HalfDamageFrom: []interface{}{
					map[string]interface{}{"name": "water", "url": "https://pokeapi.co/api/v2/type/11/"},
				},
			},
		},
		{
			ID:   4,
			Name: "poison",
			Sprites: structs.Sprites{
				GenerationViii: struct {
					BrilliantDiamondAndShiningPearl struct {
						NameIcon string `json:"name_icon"`
					} `json:"brilliant-diamond-and-shining-pearl"`
					LegendsArceus struct {
						NameIcon string `json:"name_icon"`
					} `json:"legends-arceus"`
					SwordShield struct {
						NameIcon string `json:"name_icon"`
					} `json:"sword-shield"`
				}{
					LegendsArceus: struct {
						NameIcon string `json:"name_icon"`
					}{NameIcon: "https://example.com/poison.png"},
				},
			},
		},
		{
			ID:   10,
			Name: "fire",
			Sprites: structs.Sprites{
				GenerationViii: struct {
					BrilliantDiamondAndShiningPearl struct {
						NameIcon string `json:"name_icon"`
					} `json:"brilliant-diamond-and-shining-pearl"`
					LegendsArceus struct {
						NameIcon string `json:"name_icon"`
					} `json:"legends-arceus"`
					SwordShield struct {
						NameIcon string `json:"name_icon"`
					} `json:"sword-shield"`
				}{
					LegendsArceus: struct {
						NameIcon string `json:"name_icon"`
					}{NameIcon: "https://example.com/fire.png"},
				},
			},
		},
		{ID: 11, Name: "water"},
		{ID: 6, Name: "rock"},
	}
}

func mockItems() []structs.Item {
	return []structs.Item{
		{
			ID:   1,
			Name: "fire-stone",
			Sprites: struct {
				Default string `json:"default"`
			}{Default: "https://example.com/fire-stone.png"},
		},
		{
			ID:   2,
			Name: "thunder-stone",
			Sprites: struct {
				Default string `json:"default"`
			}{Default: "https://example.com/thunder-stone.png"},
		},
	}
}

func mockRegions() []structs.Region {
	return []structs.Region{
		{
			ID:   1,
			Name: "kanto",
			Locations: []struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			}{
				{Name: "celadon-city", URL: "https://pokeapi.co/api/v2/location/85/"},
				{Name: "viridian-city", URL: "https://pokeapi.co/api/v2/location/1/"},
			},
		},
	}
}

func mockLocations() []structs.Location {
	return []structs.Location{
		{
			ID:   85,
			Name: "celadon-city",
		},
		{
			ID:   1,
			Name: "viridian-city",
		},
	}
}

func mockPokemonSpecies() []structs.PokemonSpecies {
	return []structs.PokemonSpecies{
		{
			ID:                   1,
			Name:                 "bulbasaur",
			HasGenderDifferences: false,
			HatchCounter:         20,
			IsBaby:               false,
			IsLegendary:          false,
			IsMythical:           false,
			Varieties: []struct {
				IsDefault bool `json:"is_default"`
				Pokemon   struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"pokemon"`
			}{
				{IsDefault: true, Pokemon: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "bulbasaur", URL: "https://pokeapi.co/api/v2/pokemon/1/"}},
			},
			EvolutionChain: struct {
				URL string `json:"url"`
			}{URL: "https://pokeapi.co/api/v2/evolution-chain/1/"},
		},
		{
			ID:                   2,
			Name:                 "ivysaur",
			HasGenderDifferences: false,
			HatchCounter:         20,
			IsBaby:               false,
			IsLegendary:          false,
			IsMythical:           false,
			Varieties: []struct {
				IsDefault bool `json:"is_default"`
				Pokemon   struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"pokemon"`
			}{
				{IsDefault: true, Pokemon: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "ivysaur", URL: "https://pokeapi.co/api/v2/pokemon/2/"}},
			},
			EvolutionChain: struct {
				URL string `json:"url"`
			}{URL: "https://pokeapi.co/api/v2/evolution-chain/1/"},
		},
		{
			ID:                   3,
			Name:                 "venusaur",
			HasGenderDifferences: false,
			HatchCounter:         20,
			IsBaby:               false,
			IsLegendary:          false,
			IsMythical:           false,
			Varieties: []struct {
				IsDefault bool `json:"is_default"`
				Pokemon   struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"pokemon"`
			}{
				{IsDefault: true, Pokemon: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "venusaur", URL: "https://pokeapi.co/api/v2/pokemon/3/"}},
			},
			EvolutionChain: struct {
				URL string `json:"url"`
			}{URL: "https://pokeapi.co/api/v2/evolution-chain/1/"},
		},
		{
			ID:                   4,
			Name:                 "charmander",
			HasGenderDifferences: false,
			HatchCounter:         20,
			IsBaby:               false,
			IsLegendary:          false,
			IsMythical:           false,
			Varieties: []struct {
				IsDefault bool `json:"is_default"`
				Pokemon   struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"pokemon"`
			}{
				{IsDefault: true, Pokemon: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "charmander", URL: "https://pokeapi.co/api/v2/pokemon/4/"}},
			},
			EvolutionChain: struct {
				URL string `json:"url"`
			}{URL: "https://pokeapi.co/api/v2/evolution-chain/2/"},
		},
	}
}

func mockPokemon() []structs.Pokemon {
	return []structs.Pokemon{
		{
			ID:        1,
			Name:      "bulbasaur",
			Height:    7,
			Weight:    69,
			IsDefault: true,
			Types: []struct {
				Slot int `json:"slot"`
				Type struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"type"`
			}{
				{Slot: 1, Type: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "grass", URL: "https://pokeapi.co/api/v2/type/12/"}},
				{Slot: 2, Type: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "poison", URL: "https://pokeapi.co/api/v2/type/4/"}},
			},
			Sprites: struct {
				BackDefault      string      `json:"back_default"`
				BackFemale       interface{} `json:"back_female"`
				BackShiny        string      `json:"back_shiny"`
				BackShinyFemale  interface{} `json:"back_shiny_female"`
				FrontDefault     string      `json:"front_default"`
				FrontFemale      interface{} `json:"front_female"`
				FrontShiny       string      `json:"front_shiny"`
				FrontShinyFemale interface{} `json:"front_shiny_female"`
			}{
				FrontDefault: "https://example.com/bulbasaur.png",
			},
			Cries: struct {
				Latest string `json:"latest"`
				Legacy string `json:"legacy"`
			}{Latest: "https://example.com/bulbasaur.ogg"},
		},
		{
			ID:        2,
			Name:      "ivysaur",
			Height:    10,
			Weight:    130,
			IsDefault: true,
			Types: []struct {
				Slot int `json:"slot"`
				Type struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"type"`
			}{
				{Slot: 1, Type: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "grass", URL: "https://pokeapi.co/api/v2/type/12/"}},
				{Slot: 2, Type: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "poison", URL: "https://pokeapi.co/api/v2/type/4/"}},
			},
			Sprites: struct {
				BackDefault      string      `json:"back_default"`
				BackFemale       interface{} `json:"back_female"`
				BackShiny        string      `json:"back_shiny"`
				BackShinyFemale  interface{} `json:"back_shiny_female"`
				FrontDefault     string      `json:"front_default"`
				FrontFemale      interface{} `json:"front_female"`
				FrontShiny       string      `json:"front_shiny"`
				FrontShinyFemale interface{} `json:"front_shiny_female"`
			}{
				FrontDefault: "https://example.com/ivysaur.png",
			},
			Cries: struct {
				Latest string `json:"latest"`
				Legacy string `json:"legacy"`
			}{Latest: "https://example.com/ivysaur.ogg"},
		},
		{
			ID:        3,
			Name:      "venusaur",
			Height:    20,
			Weight:    1000,
			IsDefault: true,
			Types: []struct {
				Slot int `json:"slot"`
				Type struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"type"`
			}{
				{Slot: 1, Type: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "grass", URL: "https://pokeapi.co/api/v2/type/12/"}},
				{Slot: 2, Type: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "poison", URL: "https://pokeapi.co/api/v2/type/4/"}},
			},
			Sprites: struct {
				BackDefault      string      `json:"back_default"`
				BackFemale       interface{} `json:"back_female"`
				BackShiny        string      `json:"back_shiny"`
				BackShinyFemale  interface{} `json:"back_shiny_female"`
				FrontDefault     string      `json:"front_default"`
				FrontFemale      interface{} `json:"front_female"`
				FrontShiny       string      `json:"front_shiny"`
				FrontShinyFemale interface{} `json:"front_shiny_female"`
			}{
				FrontDefault: "https://example.com/venusaur.png",
			},
			Cries: struct {
				Latest string `json:"latest"`
				Legacy string `json:"legacy"`
			}{Latest: "https://example.com/venusaur.ogg"},
		},
		{
			ID:        4,
			Name:      "charmander",
			Height:    6,
			Weight:    85,
			IsDefault: true,
			Types: []struct {
				Slot int `json:"slot"`
				Type struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"type"`
			}{
				{Slot: 1, Type: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "fire", URL: "https://pokeapi.co/api/v2/type/10/"}},
			},
			Sprites: struct {
				BackDefault      string      `json:"back_default"`
				BackFemale       interface{} `json:"back_female"`
				BackShiny        string      `json:"back_shiny"`
				BackShinyFemale  interface{} `json:"back_shiny_female"`
				FrontDefault     string      `json:"front_default"`
				FrontFemale      interface{} `json:"front_female"`
				FrontShiny       string      `json:"front_shiny"`
				FrontShinyFemale interface{} `json:"front_shiny_female"`
			}{
				FrontDefault: "https://example.com/charmander.png",
			},
			Cries: struct {
				Latest string `json:"latest"`
				Legacy string `json:"legacy"`
			}{Latest: "https://example.com/charmander.ogg"},
		},
	}
}

func mockMoves() []structs.Move {
	return []structs.Move{
		{
			ID:       22,
			Name:     "rack",
			Accuracy: 100,
			Pp:       15,
			Priority: 0,
			Power:    65,
			Type: struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			}{Name: "grass", URL: "https://pokeapi.co/api/v2/type/12/"},
			LearnedByPokemon: []struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			}{
				{Name: "bulbasaur", URL: "https://pokeapi.co/api/v2/pokemon/1/"},
				{Name: "ivysaur", URL: "https://pokeapi.co/api/v2/pokemon/2/"},
			},
		},
		{
			ID:       52,
			Name:     "flamethrower",
			Accuracy: 100,
			Pp:       15,
			Priority: 0,
			Power:    90,
			Type: struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			}{Name: "fire", URL: "https://pokeapi.co/api/v2/type/10/"},
			LearnedByPokemon: []struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			}{
				{Name: "charmander", URL: "https://pokeapi.co/api/v2/pokemon/4/"},
			},
		},
	}
}

func mockEvolutionTriggers() []structs.EvolutionTrigger {
	return []structs.EvolutionTrigger{
		{
			ID:   1,
			Name: "level-up",
			PokemonSpecies: []struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			}{
				{Name: "bulbasaur", URL: "https://pokeapi.co/api/v2/pokemon-species/1/"},
				{Name: "ivysaur", URL: "https://pokeapi.co/api/v2/pokemon-species/2/"},
			},
		},
		{
			ID:   2,
			Name: "use-item",
			PokemonSpecies: []struct {
				Name string `json:"name"`
				URL  string `json:"url"`
			}{
				{Name: "charmander", URL: "https://pokeapi.co/api/v2/pokemon-species/4/"},
			},
		},
	}
}

func mockEvolutionChains() []structs.EvolutionChain {
	return []structs.EvolutionChain{
		{
			ID: 1,
			Chain: &structs.ChainLink{
				IsBaby: false,
				Species: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "bulbasaur", URL: "https://pokeapi.co/api/v2/pokemon-species/1/"},
				EvolutionDetails: []structs.EvolutionDetail{},
				EvolvesTo: []structs.ChainLink{
					{
						IsBaby: false,
						Species: struct {
							Name string `json:"name"`
							URL  string `json:"url"`
						}{Name: "ivysaur", URL: "https://pokeapi.co/api/v2/pokemon-species/2/"},
						EvolutionDetails: []structs.EvolutionDetail{
							{
								MinLevel: 16,
								Trigger: struct {
									Name string `json:"name"`
									URL  string `json:"url"`
								}{Name: "level-up", URL: "https://pokeapi.co/api/v2/evolution-trigger/1/"},
							},
						},
						EvolvesTo: []structs.ChainLink{
							{
								IsBaby: false,
								Species: struct {
									Name string `json:"name"`
									URL  string `json:"url"`
								}{Name: "venusaur", URL: "https://pokeapi.co/api/v2/pokemon-species/3/"},
								EvolutionDetails: []structs.EvolutionDetail{
									{
										MinLevel: 32,
										Trigger: struct {
											Name string `json:"name"`
											URL  string `json:"url"`
										}{Name: "level-up", URL: "https://pokeapi.co/api/v2/evolution-trigger/1/"},
									},
								},
							},
						},
					},
				},
			},
		},
		{
			ID: 2,
			Chain: &structs.ChainLink{
				IsBaby: false,
				Species: struct {
					Name string `json:"name"`
					URL  string `json:"url"`
				}{Name: "charmander", URL: "https://pokeapi.co/api/v2/pokemon-species/4/"},
				EvolutionDetails: []structs.EvolutionDetail{},
			},
		},
	}
}
