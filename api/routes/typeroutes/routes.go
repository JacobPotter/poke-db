package typeroutes

import (
	"github.com/JacobPotter/poke-db/api/cache"
	"github.com/JacobPotter/poke-db/api/controllers"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(router *gin.RouterGroup, db *gorm.DB, c cache.Cache) {
	handler := controllers.NewTypeHandler(db, c)
	// Define routes
	router.GET("/type/:id", handler.GetType)
	router.GET("/type", handler.ListType)
}
