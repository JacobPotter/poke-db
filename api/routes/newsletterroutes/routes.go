package newsletterroutes

import (
	"github.com/JacobPotter/poke-db/api/controllers"
	"github.com/JacobPotter/poke-db/api/newsletter"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes adds the newsletter endpoints. svc may be nil, in which case
// they return 503.
func RegisterRoutes(router *gin.RouterGroup, svc *newsletter.Service) {
	handler := controllers.NewNewsletterHandler(svc)
	router.POST("/newsletter/subscribe", handler.Subscribe)
	router.POST("/newsletter/confirm", handler.Confirm)
	router.POST("/newsletter/unsubscribe", handler.Unsubscribe)
}
