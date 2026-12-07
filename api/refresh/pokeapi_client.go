package refresh

import (
	"github.com/JacobPotter/pokeapi-go"
	"github.com/JacobPotter/pokeapi-go/structs"
)

// PokeAPIClient abstracts all pokeapi-go calls so the refresh package can be
// tested without a live internet connection.
type PokeAPIClient interface {
	Resource(endpoint string, offset, limit int) (structs.Resource, error)
	PokemonSpecies(name string) (structs.PokemonSpecies, error)
	Pokemon(name string) (structs.Pokemon, error)
	Type(name string) (structs.Type, error)
	Item(name string) (structs.Item, error)
	Region(name string) (structs.Region, error)
	Location(name string) (structs.Location, error)
	Move(name string) (structs.Move, error)
	EvolutionTrigger(name string) (structs.EvolutionTrigger, error)
	EvolutionChain(id string) (structs.EvolutionChain, error)
}

// RealPokeAPIClient delegates every method to the pokeapi-go library.
type RealPokeAPIClient struct{}

func (r *RealPokeAPIClient) Resource(endpoint string, offset, limit int) (structs.Resource, error) {
	return pokeapi.Resource(endpoint, offset, limit)
}

func (r *RealPokeAPIClient) PokemonSpecies(name string) (structs.PokemonSpecies, error) {
	return pokeapi.PokemonSpecies(name)
}

func (r *RealPokeAPIClient) Pokemon(name string) (structs.Pokemon, error) {
	return pokeapi.Pokemon(name)
}

func (r *RealPokeAPIClient) Type(name string) (structs.Type, error) {
	return pokeapi.Type(name)
}

func (r *RealPokeAPIClient) Item(name string) (structs.Item, error) {
	return pokeapi.Item(name)
}

func (r *RealPokeAPIClient) Region(name string) (structs.Region, error) {
	return pokeapi.Region(name)
}

func (r *RealPokeAPIClient) Location(name string) (structs.Location, error) {
	return pokeapi.Location(name)
}

func (r *RealPokeAPIClient) Move(name string) (structs.Move, error) {
	return pokeapi.Move(name)
}

func (r *RealPokeAPIClient) EvolutionTrigger(name string) (structs.EvolutionTrigger, error) {
	return pokeapi.EvolutionTrigger(name)
}

func (r *RealPokeAPIClient) EvolutionChain(id string) (structs.EvolutionChain, error) {
	return pokeapi.EvolutionChain(id)
}
