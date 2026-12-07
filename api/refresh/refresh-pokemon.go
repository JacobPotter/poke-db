package refresh

import (
	"log"

	"github.com/JacobPotter/poke-db/api/models"
	"gorm.io/gorm/clause"
)

func (r RefreshDB) refreshPokemon() {

	var count int

	if r.Test {
		count = 50
	} else {
		count = 1500
	}

	pokemonResource, err := r.API.Resource("pokemon-species", 0, count)

	if err != nil {
		log.Printf("Failed to get pokemon: %s", err)
		return
	}

	// Failed fetches are skipped rather than left as nil entries: GORM rejects a
	// slice containing nil, which would drop every species in the run.
	pokemonSpecies := make([]*models.PokemonSpecies, 0, len(pokemonResource.Results))

	log.Printf("Found %d pokemon species", len(pokemonResource.Results))

	for _, result := range pokemonResource.Results {

		clientSpecies, err := r.API.PokemonSpecies(result.Name)

		if err != nil {
			log.Printf("Failed to get pokemon species: %s", err)
			continue
		}

		if clientSpecies.ID == 0 {
			log.Printf("Skipping pokemon species %q: empty response", result.Name)
			continue
		}

		varieties := make([]models.Pokemon, 0, len(clientSpecies.Varieties))

		for _, v := range clientSpecies.Varieties {
			if pokemon, ok := r.getPokemonVariety(v.Pokemon.Name); ok {
				varieties = append(varieties, pokemon)
			}
		}

		s := &models.PokemonSpecies{
			ID:                   uint(clientSpecies.ID),
			HasGenderDifferences: clientSpecies.HasGenderDifferences,
			HatchCounter:         clientSpecies.HatchCounter,
			IsBaby:               clientSpecies.IsBaby,
			IsLegendary:          clientSpecies.IsLegendary,
			IsMythical:           clientSpecies.IsMythical,
			Name:                 clientSpecies.Name,
			Varieties:            varieties,
		}

		pokemonSpecies = append(pokemonSpecies, s)
	}

	log.Printf("Creating %d of %d Pokemon species", len(pokemonSpecies), len(pokemonResource.Results))
	if len(pokemonSpecies) == 0 {
		return
	}

	tx := r.DB.Clauses(clause.OnConflict{
		UpdateAll: true,
	}).CreateInBatches(pokemonSpecies, 50)

	if tx.Error != nil {
		log.Printf("Error with creating pokemon species: %v", tx.Error)
	}

	log.Printf("Created # of new Pokemon species: %d", tx.RowsAffected)
}

// getPokemonVariety fetches one variety. ok is false when it could not be
// fetched, so callers skip it instead of storing a zero-value row.
func (r RefreshDB) getPokemonVariety(varietyName string) (pokemon models.Pokemon, ok bool) {
	clientPokemon, err := r.API.Pokemon(varietyName)
	if err != nil {
		log.Printf("Failed to get pokemon: %s\nError:%s", varietyName, err)
		return pokemon, false
	}
	if clientPokemon.ID == 0 || len(clientPokemon.Types) == 0 {
		log.Printf("Skipping pokemon %q: empty response or no types", varietyName)
		return pokemon, false
	}

	pokemon = models.Pokemon{
		ID:            uint(clientPokemon.ID),
		Name:          clientPokemon.Name,
		PrimaryTypeId: r.lookupTypeID(clientPokemon.Types[0].Type.Name),
		SpriteUrl:     clientPokemon.Sprites.FrontDefault,
		Cry:           clientPokemon.Cries.Latest,
		ArtworkUrl:    officialArtworkURL(uint(clientPokemon.ID)),
		Weight:        clientPokemon.Weight,
		Height:        clientPokemon.Height,
		IsDefault:     clientPokemon.IsDefault,
	}

	if len(clientPokemon.Types) > 1 {
		pokemon.SecondaryTypeId = r.lookupTypeID(clientPokemon.Types[1].Type.Name)
	}

	return pokemon, true
}

// lookupTypeID returns the ID of the named move type, or nil if it is not in
// the database. A nil ID stores NULL; a pointer to 0 would violate the foreign
// key and fail the whole species batch.
func (r RefreshDB) lookupTypeID(name string) *uint {
	var id uint
	if err := r.DB.Model(models.MoveType{}).Select("id").Where("name = ?", name).First(&id).Error; err != nil {
		log.Printf("Failed to get pokemon type %q: %s", name, err)
		return nil
	}
	return &id
}
