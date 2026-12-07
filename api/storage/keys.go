package storage

import "fmt"

// PublicPathPrefix is the API route under which stored assets are served.
const PublicPathPrefix = "/api/v1/assets/"

// PokemonSpriteKey is the key of a Pokémon's default front sprite.
func PokemonSpriteKey(id uint) string { return fmt.Sprintf("pokemon/%d/front_default.png", id) }

// PokemonArtworkKey is the key of a Pokémon's official artwork.
func PokemonArtworkKey(id uint) string { return fmt.Sprintf("pokemon/%d/official_artwork.png", id) }

// PokemonCryKey is the key of a Pokémon's latest cry.
func PokemonCryKey(id uint) string { return fmt.Sprintf("pokemon/%d/cry.ogg", id) }

// TypeIconKey is the key of a move type's name icon.
func TypeIconKey(id uint) string { return fmt.Sprintf("types/%d/name_icon.png", id) }

// ItemSpriteKey is the key of an item's default sprite.
func ItemSpriteKey(id uint) string { return fmt.Sprintf("items/%d/default.png", id) }

// PublicURL returns the API-relative URL that serves key.
func PublicURL(key string) string { return PublicPathPrefix + key }
