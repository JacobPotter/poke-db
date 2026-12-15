package models

import (
	"time"

	"github.com/lib/pq"
)

type ListPokemonResponse struct {
	Pokemon  []PokemonSpecies  `json:"pokemon"`
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
	Total    int               `json:"total"`
	Params   ListPokemonParams `json:"params"`
	NextPage string            `json:"nextPage,omitempty"`
	PrevPage string            `json:"prevPage,omitempty"`
}

type Pokemon struct {
	ID               uint             `gorm:"primary_key" json:"id,omitempty"`
	Name             string           `gorm:"unique" json:"name,omitempty"`
	PrimaryType      *MoveType        `gorm:"foreignKey:PrimaryTypeId" json:"primary_type,omitempty"`
	PrimaryTypeId    *uint            `json:"primary_type_id,omitempty"`
	SecondaryType    *MoveType        `gorm:"foreignKey:SecondaryTypeId;" json:"secondary_type,omitempty"`
	SecondaryTypeId  *uint            `json:"secondary_type_id,omitempty"`
	PokemonSpecies   *PokemonSpecies  `gorm:"foreignKey:PokemonSpeciesId" json:"pokemon_species,omitempty"`
	PokemonSpeciesId uint             `json:"pokemon_species_id,omitempty"`
	SpriteUrl        string           `json:"sprite_url,omitempty"`
	Cry              string           `json:"cry,omitempty"`
	ArtworkUrl       string           `json:"artwork_url,omitempty"`
	Weight           int              `json:"weight,omitempty"`
	Height           int              `json:"height,omitempty"`
	IsDefault        bool             `json:"is_default,omitempty"`
	BaseStats        BaseStats        `gorm:"embedded;embeddedPrefix:stat_" json:"base_stats"`
	Abilities        []PokemonAbility `gorm:"foreignKey:PokemonID;constraint:OnDelete:CASCADE" json:"abilities,omitempty"`
	LearnableMoves   []Move           `gorm:"many2many:pokemon_move_sets;" json:"learnable_moves,omitempty"`
	UpdatedAt        time.Time        `json:"-"`
}

// BaseStats are a variety's six base stats.
type BaseStats struct {
	HP             int `json:"hp"`
	Attack         int `json:"attack"`
	Defense        int `json:"defense"`
	SpecialAttack  int `json:"special_attack"`
	SpecialDefense int `json:"special_defense"`
	Speed          int `json:"speed"`
}

// Total is the sum of the six base stats.
func (s BaseStats) Total() int {
	return s.HP + s.Attack + s.Defense + s.SpecialAttack + s.SpecialDefense + s.Speed
}

// PokemonAbility is one ability slot of a variety. Slot 3 is usually the
// hidden ability.
type PokemonAbility struct {
	PokemonID uint   `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Slot      int    `gorm:"primaryKey;autoIncrement:false" json:"slot"`
	Name      string `gorm:"not null" json:"name"`
	IsHidden  bool   `json:"is_hidden"`
}

type Sprites struct {
	BackDefault      string `json:"back_default"`
	BackFemale       string `json:"back_female,omitempty"`
	BackShiny        string `json:"back_shiny"`
	BackShinyFemale  string `json:"back_shiny_female,omitempty"`
	FrontDefault     string `json:"front_default"`
	FrontFemale      string `json:"front_female,omitempty"`
	FrontShiny       string `json:"front_shiny"`
	FrontShinyFemale string `json:"front_shiny_female,omitempty"`
}

type PokemonSpecies struct {
	ID                   uint   `gorm:"primary_key" json:"id,omitempty"`
	HasGenderDifferences bool   `json:"has_gender_differences,omitempty"`
	HatchCounter         int    `json:"hatch_counter,omitempty"`
	IsBaby               bool   `json:"is_baby,omitempty"`
	IsLegendary          bool   `json:"is_legendary,omitempty"`
	IsMythical           bool   `json:"is_mythical,omitempty"`
	Name                 string `json:"name,omitempty"`
	// Genus is the English category, e.g. "Seed Pokémon".
	Genus string `json:"genus,omitempty"`
	// Generation is the PokeAPI generation name, e.g. "generation-i".
	Generation string `json:"generation,omitempty"`
	// Habitat is the PokeAPI habitat name; newer species have none.
	Habitat string `json:"habitat,omitempty"`
	// FlavorTexts are distinct English Pokédex entries, newest game first.
	FlavorTexts pq.StringArray `gorm:"type:text[]" json:"flavor_texts,omitempty" swaggertype:"array,string"`
	Varieties   []Pokemon      `json:"varieties,omitempty"`
	UpdatedAt   time.Time      `json:"-"`
}

type ListPokemonParams struct {
	PokemonName   string `form:"pokemonName" json:"pokemonName,omitempty"`
	PokemonTypeId int64  `form:"pokemonTypeId" json:"pokemonTypeId,omitempty"`
}
