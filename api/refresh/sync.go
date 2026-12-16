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

// --- Logic: per-entity sync ---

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
	abilities := make(map[uint][]models.PokemonAbility, len(species.Varieties))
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
			BaseStats:        baseStats(pokemon),
		}
		abilities[row.ID] = pokemonAbilities(pokemon)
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
		Genus:                englishGenus(species),
		Generation:           species.Generation.Name,
		Habitat:              species.Habitat.Name,
		FlavorTexts:          englishFlavorTexts(species),
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(upsertByID).Create(&speciesRow).Error; err != nil {
			return fmt.Errorf("refresh: upsert species %q: %w", name, err)
		}
		// Abilities are replaced below, so keep GORM from upserting them here.
		if err := tx.Omit(clause.Associations).Clauses(upsertByID).Create(&varieties).Error; err != nil {
			return fmt.Errorf("refresh: upsert pokemon varieties for %q: %w", name, err)
		}
		for _, variety := range varieties {
			if err := tx.Where("pokemon_id = ?", variety.ID).Delete(&models.PokemonAbility{}).Error; err != nil {
				return fmt.Errorf("refresh: clear abilities for %q: %w", variety.Name, err)
			}
			if rows := abilities[variety.ID]; len(rows) > 0 {
				if err := tx.Create(&rows).Error; err != nil {
					return fmt.Errorf("refresh: insert abilities for %q: %w", variety.Name, err)
				}
			}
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

	if err := r.DB.Clauses(upsertByID).Create(&row).Error; err != nil {
		return fmt.Errorf("refresh: upsert type %q: %w", name, err)
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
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

// SyncItem fetches and upserts one item.
func (r RefreshDB) SyncItem(name string) error {
	if r.DB == nil || r.API == nil {
		return errors.New("refresh: DB and API client are required")
	}
	item, err := r.API.Item(name)
	if err != nil {
		return fmt.Errorf("refresh: get item %q: %w", name, err)
	}
	if item.ID == 0 || item.Name == "" {
		return fmt.Errorf("refresh: empty item response for %q", name)
	}
	row := models.Item{
		GenericId: models.GenericId(item.ID),
		Name:      item.Name,
		SpriteUrl: item.Sprites.Default,
	}
	if err := r.DB.Clauses(upsertByID).Create(&row).Error; err != nil {
		return fmt.Errorf("refresh: upsert item %q: %w", name, err)
	}
	return nil
}

// SyncRegion fetches one region and upserts it with its locations.
func (r RefreshDB) SyncRegion(name string) error {
	if r.DB == nil || r.API == nil {
		return errors.New("refresh: DB and API client are required")
	}
	region, err := r.API.Region(name)
	if err != nil {
		return fmt.Errorf("refresh: get region %q: %w", name, err)
	}
	if region.ID == 0 || region.Name == "" {
		return fmt.Errorf("refresh: empty region response for %q", name)
	}
	locations := make([]models.Location, 0, len(region.Locations))
	for _, result := range region.Locations {
		location, err := r.API.Location(result.Name)
		if err != nil {
			return fmt.Errorf("refresh: get location %q in region %q: %w", result.Name, name, err)
		}
		if location.ID == 0 || location.Name == "" {
			return fmt.Errorf("refresh: empty location response for %q", result.Name)
		}
		locations = append(locations, models.Location{
			ID:   uint(location.ID),
			Name: location.Name,
		})
	}
	regionRow := models.Region{ID: uint(region.ID), Name: region.Name}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(upsertByID).Create(&regionRow).Error; err != nil {
			return fmt.Errorf("refresh: upsert region %q: %w", name, err)
		}
		for i := range locations {
			locations[i].RegionID = regionRow.ID
			if err := tx.Clauses(upsertByID).Create(&locations[i]).Error; err != nil {
				return fmt.Errorf("refresh: upsert location %q: %w", locations[i].Name, err)
			}
		}
		return nil
	})
}

// SyncMove upserts one move and links the learned-by Pokémon already present.
func (r RefreshDB) SyncMove(name string) error {
	if r.DB == nil || r.API == nil {
		return errors.New("refresh: DB and API client are required")
	}
	move, err := r.API.Move(name)
	if err != nil {
		return fmt.Errorf("refresh: get move %q: %w", name, err)
	}
	if move.ID == 0 || move.Name == "" || move.Type.Name == "" {
		return fmt.Errorf("refresh: empty move response for %q", name)
	}
	typeID, err := r.typeID(move.Type.Name)
	if err != nil {
		return err
	}
	var learnedBy []models.Pokemon
	if len(move.LearnedByPokemon) > 0 {
		names := make([]string, len(move.LearnedByPokemon))
		for i, pokemon := range move.LearnedByPokemon {
			names[i] = pokemon.Name
		}
		if err := r.DB.Where("name IN ?", names).Find(&learnedBy).Error; err != nil {
			return fmt.Errorf("refresh: lookup learned-by Pokémon for move %q: %w", name, err)
		}
	}
	row := models.Move{
		Id:               move.ID,
		Name:             move.Name,
		Accuracy:         move.Accuracy,
		Pp:               move.Pp,
		Priority:         move.Priority,
		Power:            move.Power,
		MoveTypeID:       typeID,
		LearnedByPokemon: learnedBy,
	}
	if err := r.DB.Clauses(upsertByID).Create(&row).Error; err != nil {
		return fmt.Errorf("refresh: upsert move %q: %w", name, err)
	}
	return nil
}

// --- Helpers: type relation IDs ---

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

// --- Logic: evolution chains ---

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

// --- Logic: asset mirroring ---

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

// AssetTasks returns mirror tasks for upstream assets still referenced by DB rows.
func (r RefreshDB) AssetTasks() ([]tasks.DownloadAssetTask, error) {
	if r.DB == nil {
		return nil, errors.New("refresh: DB is nil")
	}
	jobs, err := r.collectAssetJobs()
	if err != nil {
		return nil, err
	}
	tasksToPublish := make([]tasks.DownloadAssetTask, 0, len(jobs))
	for _, job := range jobs {
		var kind tasks.AssetKind
		switch job.model.(type) {
		case *models.Pokemon:
			switch job.column {
			case "sprite_url":
				kind = tasks.AssetSprite
			case "artwork_url":
				kind = tasks.AssetArtwork
			case "cry":
				kind = tasks.AssetCry
			}
		case *models.MoveType:
			kind = tasks.AssetTypeIcon
		case *models.Item:
			kind = tasks.AssetItemSprite
		}
		if kind == "" {
			return nil, fmt.Errorf("refresh: unsupported asset source %T.%s", job.model, job.column)
		}
		task := tasks.DownloadAssetTask{Kind: kind, EntityID: job.id, SourceURL: job.upstream, Key: job.key}
		if err := task.Validate(); err != nil {
			return nil, err
		}
		tasksToPublish = append(tasksToPublish, task)
	}
	return tasksToPublish, nil
}

// --- Config: upsert on ID ---

var upsertByID = clause.OnConflict{
	Columns:   []clause.Column{{Name: "id"}},
	UpdateAll: true,
}
