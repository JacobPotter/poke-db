package controllers

import (
	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
)

// --- Wiring: handler, database and cache ---

// EvolutionHandler serves evolution chains and chain links.
type EvolutionHandler struct {
	db    *gorm.DB
	cache cache.Cache
}

// NewEvolutionHandler creates an EvolutionHandler. c caches evolution tree
// responses; it may be nil to disable caching.
func NewEvolutionHandler(db *gorm.DB, c cache.Cache) *EvolutionHandler {
	return &EvolutionHandler{db: db, cache: c}
}

// --- Logic: HTTP handlers and their queries ---

// GetEvolutionChain returns an evolution chain with its full tree of links.
// Responses are cached under poke:evolution:{id} for 24h.
//
// @Summary Get evolution chain
// @Description Get evolution chain by id
// @Tags evolution
// @Produce json
// @Param id path int true "Evolution chain id"
// @Success 200 {object} models.EvolutionChain
// @Header 200 {string} X-Cache "HIT or MISS"
// @Router /evolution/{id} [get]
func (e *EvolutionHandler) GetEvolutionChain(c *gin.Context) {
	id := c.Param("id")
	serveCached(c, e.cache, cache.EvolutionKey(id), cache.EvolutionTTL, func() (int, any) {
		return e.loadEvolutionChain(id)
	})
}

func (e *EvolutionHandler) loadEvolutionChain(id string) (int, any) {
	var evolutionChain models.EvolutionChain
	if err := e.db.
		Preload(clause.Associations).
		Preload("ChainLink."+clause.Associations).
		Preload("ChainLink.EvolvesTo."+clause.Associations).
		Preload("ChainLink.EvolvesTo.EvolvesTo."+clause.Associations).
		Preload("ChainLink.EvolvesTo.EvolvesTo.EvolvesTo."+clause.Associations).
		First(&evolutionChain, id).Error; err != nil {
		return http.StatusNotFound, gin.H{"error": "Evolution Chain not found"}
	}
	return http.StatusOK, evolutionChain
}

func selectFromVarieties(db *gorm.DB) *gorm.DB {
	return db.Order("id ASC").Select("id", "name", "sprite_url", "pokemon_species_id")
}
func selectFromSpecies(db *gorm.DB) *gorm.DB {
	return db.Select("id", "name").Preload("Varieties", selectFromVarieties)
}

// GetEvolutionChainLink returns an evolution chain link with the links it
// evolves from and to. Responses are cached under poke:evolution:chain:{id}
// for 24h.
//
// @Summary Get evolution chain link
// @Description Get evolution chain link by id
// @Tags evolution
// @Produce json
// @Param id path int true "Evolution chain link id"
// @Success 200 {object} models.EvolutionChainLink
// @Header 200 {string} X-Cache "HIT or MISS"
// @Router /evolution/chain/{id} [get]
func (e *EvolutionHandler) GetEvolutionChainLink(c *gin.Context) {
	id := c.Param("id")
	serveCached(c, e.cache, cache.EvolutionLinkKey(id), cache.EvolutionTTL, func() (int, any) {
		return e.loadEvolutionChainLink(id)
	})
}

func (e *EvolutionHandler) loadEvolutionChainLink(id string) (int, any) {
	var evolutionChain models.EvolutionChainLink
	if err := e.db.
		Preload(clause.Associations).
		Preload("PokemonSpecies", selectFromSpecies).
		Preload("EvolvesFrom.PokemonSpecies", selectFromSpecies).
		Preload("EvolvesFrom.EvolvesTo.PokemonSpecies", selectFromSpecies).
		Preload("EvolvesFrom.EvolvesFrom.PokemonSpecies", selectFromSpecies).
		Preload("EvolvesFrom.EvolvesFrom.EvolvesTo.PokemonSpecies", selectFromSpecies).
		Preload("EvolvesFrom.EvolutionDetails."+clause.Associations).
		Preload("EvolvesFrom.EvolvesTo.EvolutionDetails."+clause.Associations).
		Preload("EvolvesFrom.EvolvesFrom.EvolutionDetails."+clause.Associations).
		Preload("EvolvesFrom.EvolvesFrom.EvolvesTo.EvolutionDetails."+clause.Associations).
		Preload("EvolutionDetails."+clause.Associations).
		Preload("EvolvesTo.EvolutionDetails."+clause.Associations).
		Preload("EvolvesTo.PokemonSpecies", selectFromSpecies).
		Preload("EvolvesTo.EvolvesTo.PokemonSpecies", selectFromSpecies).
		Preload("EvolvesTo.EvolvesTo.EvolutionDetails."+clause.Associations).
		First(&evolutionChain, id).Error; err != nil {
		return http.StatusNotFound, gin.H{"error": "Evolution Chain not found"}
	}
	return http.StatusOK, evolutionChain
}

func (e *EvolutionHandler) ListEvolutionChains(c *gin.Context) {

	var evolutionChains []models.EvolutionChain

	if tx := e.db.
		Preload(clause.Associations).
		Preload("ChainLink." + clause.Associations).
		Preload("ChainLink.EvolvesTo." + clause.Associations).
		Preload("ChainLink.EvolvesTo.EvolutionDetails." + clause.Associations).
		Preload("ChainLink.EvolvesTo.EvolvesTo." + clause.Associations).
		Preload("ChainLink.EvolvesTo.EvolvesTo.EvolutionDetails." + clause.Associations).
		Preload("ChainLink.EvolvesTo.EvolvesTo.EvolvesTo." + clause.Associations).
		Preload("ChainLink.EvolvesTo.EvolvesTo.EvolvesTo.EvolutionDetails." + clause.Associations).
		Find(&evolutionChains); tx.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Error while listing evolution chains"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"evolutionChains": evolutionChains})

}
