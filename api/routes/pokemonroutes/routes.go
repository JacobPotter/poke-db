package pokemonroutes

import (
	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/controllers"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(router *gin.RouterGroup, db *gorm.DB, c cache.Cache) {
	handler := controllers.NewPokemonHandler(db, c)
	// Define routes
	router.GET("/pokemon/:id", handler.GetPokemon)
	router.GET("/pokemon", handler.ListPokemon)
}
