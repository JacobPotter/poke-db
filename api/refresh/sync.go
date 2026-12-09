package refresh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/tasks"
	"github.com/JacobPotter/pokeapi-go/structs"
	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SyncPokemon fetches one species and all of its varieties, then upserts them.
// A missing move type is a retryable dependency failure rather than a partial row.
func (r RefreshDB) SyncPokemon(name string) error {
	if r.DB == nil || r.API == nil {
		return errors.New("refresh: DB and API client are required")
	}
	species, err := r.API.PokemonSpecies(name)
	if err != nil {
		return fmt.Errorf("refresh: get species %q: %w", name, err)
	}
	if species.ID == 0 || species.Name == "" {
		return fmt.Errorf("refresh: empty species response for %q", name)
	}
	if len(species.Varieties) == 0 {
		return fmt.Errorf("refresh: species %q has no varieties", name)
	}

	varieties := make([]models.Pokemon, 0, len(species.Varieties))
	for _, variety := range species.Varieties {
		pokemon, err := r.API.Pokemon(variety.Pokemon.Name)
		if err != nil {
			return fmt.Errorf("refresh: get pokemon %q: %w", variety.Pokemon.Name, err)
		}
		if pokemon.ID == 0 || len(pokemon.Types) == 0 {
			return fmt.Errorf("refresh: empty pokemon response for %q", variety.Pokemon.Name)
		}
		primary, err := r.typeID(pokemon.Types[0].Type.Name)
		if err != nil {
			return err
		}
		row := models.Pokemon{
			ID:               uint(pokemon.ID),
			Name:             pokemon.Name,
			PrimaryTypeId:    &primary,
			PokemonSpeciesId: uint(species.ID),
			SpriteUrl:        pokemon.Sprites.FrontDefault,
			Cry:              pokemon.Cries.Latest,
			ArtworkUrl:       officialArtworkURL(uint(pokemon.ID)),
			Weight:           pokemon.Weight,
			Height:           pokemon.Height,
			IsDefault:        pokemon.IsDefault,
		}
		if len(pokemon.Types) > 1 {
			secondary, err := r.typeID(pokemon.Types[1].Type.Name)
			if err != nil {
				return err
			}
			row.SecondaryTypeId = &secondary
		}
		varieties = append(varieties, row)
	}

	speciesRow := models.PokemonSpecies{
		ID:                   uint(species.ID),
		HasGenderDifferences: species.HasGenderDifferences,
		HatchCounter:         species.HatchCounter,
		IsBaby:               species.IsBaby,
		IsLegendary:          species.IsLegendary,
		IsMythical:           species.IsMythical,
		Name:                 species.Name,
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(upsertByID).Create(&speciesRow).Error; err != nil {
			return fmt.Errorf("refresh: upsert species %q: %w", name, err)
		}
		if err := tx.Clauses(upsertByID).Create(&varieties).Error; err != nil {
			return fmt.Errorf("refresh: upsert pokemon varieties for %q: %w", name, err)
		}
		return nil
	})
}

// SyncType upserts one move type and all of its damage-relation IDs.
func (r RefreshDB) SyncType(name string) error {
	if r.DB == nil || r.API == nil {
		return errors.New("refresh: DB and API client are required")
	}
	typeData, err := r.API.Type(name)
	if err != nil {
		return fmt.Errorf("refresh: get type %q: %w", name, err)
	}
	if typeData.ID == 0 || typeData.Name == "" {
		return fmt.Errorf("refresh: empty type response for %q", name)
	}
	icon := typeData.Sprites.GenerationViii.LegendsArceus.NameIcon
	row := models.MoveType{GenericId: models.GenericId(typeData.ID), Name: typeData.Name, ImgUrl: icon}

	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(upsertByID).Create(&row).Error; err != nil {
			return fmt.Errorf("refresh: upsert type %q: %w", name, err)
		}
		relations := []struct {
			column string
			value  any
		}{
			{"double_damage_to", typeData.DamageRelations.DoubleDamageTo},
			{"half_damage_to", typeData.DamageRelations.HalfDamageTo},
			{"no_damage_to", typeData.DamageRelations.NoDamageTo},
			{"double_damage_from", typeData.DamageRelations.DoubleDamageFrom},
			{"half_damage_from", typeData.DamageRelations.HalfDamageFrom},
			{"no_damage_from", typeData.DamageRelations.NoDamageFrom},
		}
		updates := make(map[string]any, len(relations))
		for _, relation := range relations {
			ids, err := typeRelationIDs(tx, relation.value)
			if err != nil {
				return fmt.Errorf("refresh: type %q %s: %w", name, relation.column, err)
			}
			updates[relation.column] = pq.Int64Array(ids)
		}
		if err := tx.Model(&models.MoveType{}).Where("id = ?", typeData.ID).Updates(updates).Error; err != nil {
			return fmt.Errorf("refresh: update damage relations for type %q: %w", name, err)
		}
		return nil
	})
}

func typeRelationIDs(tx *gorm.DB, value any) ([]int64, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("encode type relation: %w", err)
	}
	var links []DamageLink
	if err := json.Unmarshal(raw, &links); err != nil {
		return nil, fmt.Errorf("decode type relation: %w", err)
	}
	ids := make([]int64, 0, len(links))
	for _, link := range links {
		var id uint
		if err := tx.Model(&models.MoveType{}).Select("id").Where("name = ?", link.Name).First(&id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, fmt.Errorf("%w: type %q", ErrDependencyMissing, link.Name)
			}
			return nil, fmt.Errorf("lookup damage type %q: %w", link.Name, err)
		}
		ids = append(ids, int64(id))
	}
	return ids, nil
}

func (r RefreshDB) typeID(name string) (uint, error) {
	var row models.MoveType
	if err := r.DB.Select("id").Where("name = ?", name).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, fmt.Errorf("%w: move type %q", ErrDependencyMissing, name)
		}
		return 0, fmt.Errorf("refresh: lookup move type %q: %w", name, err)
	}
	return uint(row.GenericId), nil
}

// SyncEvolutionChain fetches, validates and upserts one evolution chain.
func (r RefreshDB) SyncEvolutionChain(id string) error {
	if r.DB == nil || r.API == nil {
		return errors.New("refresh: DB and API client are required")
	}
	chain, err := r.API.EvolutionChain(id)
	if err != nil {
		return fmt.Errorf("refresh: get evolution chain %q: %w", id, err)
	}
	if chain.ID == 0 || chain.Chain == nil {
		return fmt.Errorf("refresh: empty evolution chain response for %q", id)
	}
	if err := r.ensureChainTriggers(chain.Chain); err != nil {
		return err
	}
	root, err := r.buildChainLink(chain.Chain, nil)
	if err != nil {
		return err
	}
	var babyTriggerItem *models.Item
	if result, ok := chain.BabyTriggerItem.(structs.Result); ok && result.Name != "" {
		var item models.Item
		if err := r.DB.Where("name = ?", result.Name).First(&item).Error; err == nil {
			babyTriggerItem = &item
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("refresh: lookup baby trigger item %q: %w", result.Name, err)
		}
	}
	row := models.EvolutionChain{ID: uint(chain.ID), BabyTriggerItem: babyTriggerItem, ChainLink: root}
	if err := r.DB.Clauses(upsertByID).Create(&row).Error; err != nil {
		return fmt.Errorf("refresh: upsert evolution chain %q: %w", id, err)
	}
	return nil
}

func (r RefreshDB) ensureChainTriggers(link *structs.ChainLink) error {
	if link == nil {
		return nil
	}
	for _, detail := range link.EvolutionDetails {
		if detail.Trigger.Name == "" {
			continue
		}
		trigger, err := r.API.EvolutionTrigger(detail.Trigger.Name)
		if err != nil {
			return fmt.Errorf("refresh: get evolution trigger %q: %w", detail.Trigger.Name, err)
		}
		if trigger.ID == 0 {
			return fmt.Errorf("refresh: empty evolution trigger response for %q", detail.Trigger.Name)
		}
		row := models.EvolutionTrigger{ID: uint(trigger.ID), Name: trigger.Name}
		if err := r.DB.Clauses(upsertByID).Create(&row).Error; err != nil {
			return fmt.Errorf("refresh: upsert evolution trigger %q: %w", trigger.Name, err)
		}
	}
	for i := range link.EvolvesTo {
		if err := r.ensureChainTriggers(&link.EvolvesTo[i]); err != nil {
			return err
		}
	}
	return nil
}

func (r RefreshDB) buildChainLink(link *structs.ChainLink, previousID *uint) (models.EvolutionChainLink, error) {
	if link == nil {
		return models.EvolutionChainLink{}, errors.New("refresh: evolution chain has an empty link")
	}
	var species models.PokemonSpecies
	if err := r.DB.Where("name = ?", link.Species.Name).First(&species).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.EvolutionChainLink{}, fmt.Errorf("%w: pokemon species %q", ErrDependencyMissing, link.Species.Name)
		}
		return models.EvolutionChainLink{}, fmt.Errorf("refresh: lookup species %q: %w", link.Species.Name, err)
	}
	model := models.EvolutionChainLink{
		ID:               species.ID,
		IsBaby:           link.IsBaby,
		PokemonSpecies:   species,
		PokemonSpeciesId: species.ID,
		EvolutionDetails: r.getEvolutionDetailsModelFromApi(link.EvolutionDetails),
		EvolvesFromId:    previousID,
	}
	for _, child := range link.EvolvesTo {
		parent := species.ID
		childModel, err := r.buildChainLink(&child, &parent)
		if err != nil {
			return models.EvolutionChainLink{}, err
		}
		model.EvolvesTo = append(model.EvolvesTo, childModel)
	}
	return model, nil
}

// MirrorAssetTask mirrors one asset task into object storage and updates its DB URL.
func (r RefreshDB) MirrorAssetTask(ctx context.Context, task tasks.DownloadAssetTask) error {
	if r.DB == nil {
		return errors.New("refresh: DB is nil")
	}
	if r.Store == nil {
		return errors.New("refresh: asset store is nil")
	}
	if err := task.Validate(); err != nil {
		return err
	}
	job := assetJob{id: task.EntityID, upstream: task.SourceURL, key: task.Key}
	switch task.Kind {
	case tasks.AssetSprite:
		job.model, job.column = &models.Pokemon{}, "sprite_url"
	case tasks.AssetArtwork:
		job.model, job.column = &models.Pokemon{}, "artwork_url"
	case tasks.AssetCry:
		job.model, job.column = &models.Pokemon{}, "cry"
	case tasks.AssetTypeIcon:
		job.model, job.column = &models.MoveType{}, "img_url"
	case tasks.AssetItemSprite:
		job.model, job.column = &models.Item{}, "sprite_url"
	}
	fetcher := r.Fetcher
	if fetcher == nil {
		fetcher = NewHTTPAssetFetcher()
	}
	_, err := r.mirrorAsset(ctx, fetcher, job)
	if errors.Is(err, ErrAssetNotFound) {
		return r.updateAssetColumn(job, "")
	}
	if err != nil {
		return fmt.Errorf("refresh: mirror asset %q: %w", task.Key, err)
	}
	return nil
}

var upsertByID = clause.OnConflict{
	Columns:   []clause.Column{{Name: "id"}},
	UpdateAll: true,
}
