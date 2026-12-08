package routes

import (
	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/metrics"
	"github.com/JacobPotter/poke-db/api/routes/assetroutes"
	"github.com/JacobPotter/poke-db/api/routes/evolutionroutes"
	"github.com/JacobPotter/poke-db/api/routes/healthroutes"
	"github.com/JacobPotter/poke-db/api/routes/pokemonroutes"
	"github.com/JacobPotter/poke-db/api/routes/typeroutes"
	"github.com/JacobPotter/poke-db/api/storage"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// SetupRouter initializes and configures a new gin.Engine instance with default middleware.
// It registers various routes for handling Pokemon, Evolution, Move, and Type related operations.
// The provided db parameter is used to create instances of the corresponding handlers.
// store serves static assets; it may be nil, in which case asset requests return 503.
// c caches hot read endpoints (cache-aside); it may be nil to read straight from db.
// Returns the configured gin.Engine instance.
func SetupRouter(db *gorm.DB, store storage.ObjectStore, c cache.Cache) *gin.Engine {

	router := gin.Default()
	router.Use(metrics.Middleware())
	metrics.RegisterRoutes(router)

	healthroutes.RegisterRoutes(router, db)

	v1 := router.Group("/api/v1")
	{
		pokemonroutes.RegisterRoutes(v1, db, c)
		typeroutes.RegisterRoutes(v1, db, c)
		evolutionroutes.RegisterRoutes(v1, db, c)
		assetroutes.RegisterRoutes(v1, store)
		healthroutes.RegisterRoutes(v1, db)
	}
	return router
}
