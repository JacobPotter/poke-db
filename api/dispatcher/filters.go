package dispatcher

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/JacobPotter/pokeapi-go/structs"
)

// --- Config: entities, ID ranges, filters and generation ranges ---

type Entity string

const (
	EntityPokemon   Entity = "pokemon"
	EntityTypes     Entity = "types"
	EntityItems     Entity = "items"
	EntityRegions   Entity = "regions"
	EntityMoves     Entity = "moves"
	EntityEvolution Entity = "evolution"
	EntityAssets    Entity = "assets"
)

type IDRange struct {
	Start uint `json:"start"`
	End   uint `json:"end"`
}

// Filter selects which indexed PokeAPI resources should be dispatched.
type Filter struct {
	All         bool     `json:"all,omitempty"`
	Generations []int    `json:"generations,omitempty"`
	IDs         []uint   `json:"ids,omitempty"`
	Range       *IDRange `json:"range,omitempty"`
	Entities    []Entity `json:"entities,omitempty"`
	Limit       int      `json:"limit,omitempty"`
}

var generationRanges = map[int]IDRange{
	1: {Start: 1, End: 151},
	2: {Start: 152, End: 251},
	3: {Start: 252, End: 386},
	4: {Start: 387, End: 493},
	5: {Start: 494, End: 649},
	6: {Start: 650, End: 721},
	7: {Start: 722, End: 809},
	8: {Start: 810, End: 905},
	9: {Start: 906, End: 1025},
}

// --- Logic: validate and apply a filter ---

func (f Filter) Validate() error {
	if f.Limit < 0 {
		return errors.New("dispatcher: limit must not be negative")
	}
	if f.Range != nil && (f.Range.Start == 0 || f.Range.End < f.Range.Start) {
		return errors.New("dispatcher: range must have positive start and end >= start")
	}
	for _, generation := range f.Generations {
		if _, ok := generationRanges[generation]; !ok {
			return fmt.Errorf("dispatcher: generation %d is outside 1..9", generation)
		}
	}
	for _, entity := range f.Entities {
		switch entity {
		case EntityPokemon, EntityTypes, EntityItems, EntityRegions, EntityMoves, EntityEvolution:
		default:
			return fmt.Errorf("dispatcher: unknown entity %q", entity)
		}
	}
	return nil
}

func (f Filter) SelectedEntities() []Entity {
	if f.All || len(f.Entities) == 0 {
		return []Entity{EntityTypes, EntityItems, EntityRegions, EntityPokemon, EntityMoves, EntityEvolution}
	}
	return f.Entities
}

// Apply filters index results by entity, ID, inclusive range and generation.
func (f Filter) Apply(entity Entity, results []structs.Result) ([]structs.Result, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	ids := make(map[uint]struct{}, len(f.IDs))
	for _, id := range f.IDs {
		ids[id] = struct{}{}
	}
	var output []structs.Result
	for _, result := range results {
		if len(ids) == 0 && f.Range == nil && len(f.Generations) == 0 {
			output = append(output, result)
			continue
		}
		id, err := resourceID(result)
		if err != nil {
			return nil, err
		}
		if len(ids) > 0 {
			if _, ok := ids[id]; !ok {
				continue
			}
		}
		if f.Range != nil && (id < f.Range.Start || id > f.Range.End) {
			continue
		}
		if len(f.Generations) > 0 {
			if entity != EntityPokemon || !matchesGeneration(id, f.Generations) {
				continue
			}
		}
		output = append(output, result)
	}
	return output, nil
}

// --- Helpers: resource IDs and generations ---

func resourceID(result structs.Result) (uint, error) {
	resourceURL, err := url.Parse(result.URL)
	if err != nil {
		return 0, fmt.Errorf("dispatcher: parse resource URL %q: %w", result.URL, err)
	}
	parts := strings.Split(strings.Trim(resourceURL.Path, "/"), "/")
	if len(parts) == 0 {
		return 0, fmt.Errorf("dispatcher: resource %q has no numeric ID", result.Name)
	}
	id, err := strconv.ParseUint(parts[len(parts)-1], 10, 64)
	if err != nil {
		id, err = strconv.ParseUint(result.Name, 10, 64)
	}
	if err != nil || id == 0 {
		return 0, fmt.Errorf("dispatcher: resource %q has no numeric ID", result.Name)
	}
	return uint(id), nil
}

func matchesGeneration(id uint, generations []int) bool {
	for _, generation := range generations {
		r := generationRanges[generation]
		if id >= r.Start && id <= r.End {
			return true
		}
	}
	return false
}
