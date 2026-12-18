package controllers

import (
	"fmt"
	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"strconv"
)

// @BasePath /api/v1

// --- Wiring: handler, database and cache ---

// PokemonHandler represents a handler for Pokemon-related operations.
type PokemonHandler struct {
	db    *gorm.DB
	cache cache.Cache
}

// NewPokemonHandler creates a new PokemonHandler instance with the provided *gorm.DB as the database connection.
// This function is used to initialize a PokemonHandler object and return its pointer.
// The returned PokemonHandler instance can be used to handle Pokemon-related operations like creating, retrieving, updating, and deleting Pokemon.
// The *gorm.DB parameter is used to establish a connection with the database and perform database operations.
// It should be a valid pointer to a *gorm.DB object.
// c caches GET /pokemon/:id responses; it may be nil to disable caching.
// Example usage:
//
//	handler := NewPokemonHandler(db, c)
//	router.POST("/pokemon", handler.CreatePokemon)
//	router.GET("/pokemon/:id", handler.GetPokemon)
//	router.GET("/pokemon", handler.ListPokemon)
//	router.PUT("/pokemon/:id", handler.UpdatePokemon)
//	router.DELETE("/pokemon/:id", handler.DeletePokemon)
func NewPokemonHandler(db *gorm.DB, c cache.Cache) *PokemonHandler {
	return &PokemonHandler{
		db:    db,
		cache: c,
	}
}

// CreatePokemon creates a new Pokemon by parsing the JSON payload from the request body.
// If the JSON payload is invalid, it returns a 400 Bad Request response.
// After successfully creating the Pokemon, it returns a 201 Created response with the created data.
// This method is a handler for the "/pokemon" POST route.
//
// @Summary Creates Pokemon
//
// @Description create a new pokemon
//
// @Tags pokemon
//
// @Accept json
//
// @Produce json
//
// @Param data body models.Pokemon true "The new pokemon"
//
// @Success 201 {object} models.Pokemon
//
// @Router /pokemon [post]
//func (h *PokemonHandler) CreatePokemon(c *gin.Context) {
//	var pokemon models.PokemonSpecies
//
//	if err := c.ShouldBindJSON(&pokemon); err != nil {
//		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
//		return
//	}
//	h.db.Create(&pokemon)
//	c.JSON(http.StatusCreated, pokemon)
//}

// --- Logic: HTTP handlers ---

// GetPokemon retrieves the details of a Pokemon based on the given GenericId.
// It first retrieves the Pokemon from the database using the provided GenericId.
// If the Pokemon is not found, it returns a 404 Not Found response.
// If the Pokemon is found, it returns a 200 OK response with the Pokemon data.
// Responses are cached under poke:species:{id} for 24h (X-Cache: HIT or MISS).
//
// @Summary Get Pokemon
//
// @Description Get pokemon by GenericId
//
// @Tags pokemon
//
// @Accept json
//
// @Param id  path int true "Pokemon GenericId"
//
// @Produce json
//
// @Success 200 {object} models.PokemonSpecies
//
// @Header 200 {string} X-Cache "HIT or MISS"
//
// @Router /pokemon/{id} [get]
func (h *PokemonHandler) GetPokemon(c *gin.Context) {
	id := c.Param("id")
	key := id
	if n, err := strconv.Atoi(id); err == nil {
		// Canonical key, so /pokemon/025 and /pokemon/25 share one entry and
		// cache.Invalidator.InvalidatePokemon(25) removes it.
		key = strconv.Itoa(n)
	}
	serveCached(c, h.cache, cache.SpeciesKey(key), cache.SpeciesTTL, func() (int, any) {
		var pokemon models.PokemonSpecies
		err := h.db.WithContext(c.Request.Context()).
			Preload("Varieties", func(db *gorm.DB) *gorm.DB {
				return db.Order("id ASC")
			}).
			Preload("Varieties.PrimaryType").
			Preload("Varieties.SecondaryType").
			Preload("Varieties.Abilities", func(db *gorm.DB) *gorm.DB {
				return db.Order("slot ASC")
			}).
			First(&pokemon, id).Error
		if err != nil {
			return http.StatusNotFound, gin.H{"error": "Pokemon not found"}
		}
		return http.StatusOK, pokemon
	})
}

// ListPokemon fetches all Pokemon from the database and returns them as JSON data in the HTTP response.
// If there is an error fetching the Pokemon, it returns a 500 Internal Server Error response.
// This method is a handler for the "/pokemon" GET route.
//
// @Summary List Pokemon
//
// @Description List Pokemon
//
// @Tags pokemon
//
// @Accept json
//
// @Produce json
//
// @Success 200 {object} models.ListPokemonResponse
//
// @Router /pokemon [get]
func (h *PokemonHandler) ListPokemon(c *gin.Context) {
	var pokemon []models.PokemonSpecies
	var queryParams models.ListPokemonParams

	hostPath := c.Request.Host + c.Request.URL.Path

	page, pageSize := models.GetPaginationQueryParams(c)

	if err := c.ShouldBind(&queryParams); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var count int64

	tx := h.db.WithContext(c.Request.Context()).Model(&models.PokemonSpecies{}).
		Session(&gorm.Session{})

	if queryParams.PokemonName != "" {
		tx = tx.Where("name LIKE ?", fmt.Sprintf("%%%s%%", queryParams.PokemonName))
	}

	if queryParams.PokemonTypeId != 0 {
		// A subquery, not a join: a species whose forms share the type
		// (Gengar and Mega Gengar) must still count, and list, once.
		tx = tx.Where(
			"pokemon_species.id IN (?)",
			h.db.Model(&models.Pokemon{}).
				Select("pokemon_species_id").
				Where("primary_type_id = ? OR secondary_type_id = ?", queryParams.PokemonTypeId, queryParams.PokemonTypeId),
		)
	}

	tx = tx.Count(&count)

	if tx.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch Pokemon"})
		return
	}

	// Flavor texts are omitted to keep list pages small; GET /pokemon/:id has them.
	tx = tx.Debug().Scopes(models.Paginate(page, pageSize)).
		Omit("flavor_texts").
		Preload("Varieties", func(db *gorm.DB) *gorm.DB {
			return db.Order("id ASC")
		}).
		Preload("Varieties.PrimaryType").
		Preload("Varieties.SecondaryType").
		Order(clause.OrderByColumn{
			Column: clause.Column{Name: "pokemon_species.id"},
		}).Find(&pokemon)

	if tx.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch Pokemon"})
		return
	}

	var nextPage string

	if page < int(count)/pageSize {
		nextPage = fmt.Sprintf("https://%s?page=%d&pageSize=%d", hostPath, page+1, pageSize)
	}

	var prevPage string

	if page > 1 {
		prevPage = fmt.Sprintf("https://%s?page=%d&pageSize=%d", hostPath, page-1, pageSize)
	}

	c.JSON(http.StatusOK, models.ListPokemonResponse{
		Pokemon:  pokemon,
		Page:     page,
		PageSize: pageSize,
		Total:    int(count),
		Params:   queryParams,
		NextPage: nextPage,
		PrevPage: prevPage,
	})
}

// UpdatePokemon updates the details of a Pokemon based on the provided GenericId.
// It first retrieves the Pokemon from the database using the provided GenericId.
// If the Pokemon is not found, it returns a 404 Not Found response with an error message.
// If the JSON payload is invalid, it returns a 400 Bad Request response with the error details.
// If the update is successful, it updates the Pokemon in the database and returns a 200 OK response with the updated Pokemon data.
//
// @Summary Update Pokemon
//
// @Description Update pokemon by GenericId
//
// @Tags pokemon
//
// @Accept json
//
// @Produce json
//
// @Param id  path int true "Pokemon GenericId"
//
// @Param data body models.Pokemon true "The updated pokemon"
//
// @Success 200 {object} models.Pokemon
//
// @Router /pokemon/{id} [put]
//func (h *PokemonHandler) UpdatePokemon(c *gin.Context) {
//	id := c.Param("id")
//	var pokemon models.PokemonSpecies
//	if err := h.db.Model(&pokemon).Where("id = ?", id).First(&pokemon).Error; err != nil {
//		c.JSON(http.StatusNotFound, gin.H{"error": "Pokemon not found"})
//		return
//	}
//
//	var updatedPokemon models.PokemonSpecies
//	if err := c.ShouldBindJSON(&updatedPokemon); err != nil {
//		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
//		return
//	}
//
//	h.db.Model(&pokemon).Updates(updatedPokemon)
//	c.JSON(http.StatusOK, updatedPokemon)
//}

// DeletePokemon deletes a Pokemon from the database based on the provided GenericId.
// It first retrieves the Pokemon from the database using the provided GenericId.
// If the Pokemon is not found, it returns a 404 Not Found response with an error message.
// If the delete operation encounters an error, it returns a 500 Internal Server Error response with an error message.
// If the delete operation is successful, it returns a 200 OK response with a success message.
//
// @Summary Delete Pokemon
//
// @Description Delete pokemon by GenericId
//
// @Tags pokemon
//
// @Accept json
//
// @Produce json
//
// @Param id  path int true "Pokemon GenericId"
//
// @Success 200 {string} string "deleted"
//
// @Router /pokemon/{id} [delete]
//func (h *PokemonHandler) DeletePokemon(c *gin.Context) {
//	id := c.Param("id")
//	var pokemon models.PokemonSpecies
//	if err := h.db.First(&pokemon, id).Error; err != nil {
//		c.JSON(http.StatusNotFound, gin.H{"error": "Pokemon not found"})
//		return
//	}
//
//	if err := h.db.Delete(&pokemon).Error; err != nil {
//		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete Pokemon"})
//		return
//	}
//
//	c.JSON(http.StatusOK, gin.H{"data": "Pokemon deleted successfully"})
//}
