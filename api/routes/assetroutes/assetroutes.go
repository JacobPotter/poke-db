package assetroutes

import (
	"github.com/JacobPotter/poke-db/api/controllers"
	"github.com/JacobPotter/poke-db/api/storage"
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(router *gin.RouterGroup, store storage.ObjectStore) {
	handler := controllers.NewAssetHandler(store)
	router.GET("/assets/*key", handler.GetAsset)
	router.HEAD("/assets/*key", handler.GetAsset)
}
