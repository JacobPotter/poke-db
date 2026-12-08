package evolutionroutes

import (
	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/controllers"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(router *gin.RouterGroup, db *gorm.DB, c cache.Cache) {
	handler := controllers.NewEvolutionHandler(db, c)
	// Define routes
	router.GET("/evolution/:id", handler.GetEvolutionChain)
	router.GET("/evolution/chain/:id", handler.GetEvolutionChainLink)
	router.GET("/evolution", handler.ListEvolutionChains)
}
