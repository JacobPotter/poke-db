// Package accountroutes registers the account endpoints.
package accountroutes

import (
	"github.com/JacobPotter/poke-db/api/accounts"
	"github.com/JacobPotter/poke-db/api/controllers"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes adds the account endpoints. svc may be nil, in which case
// they return 503.
func RegisterRoutes(router *gin.RouterGroup, svc *accounts.Service) {
	h := controllers.NewAccountHandler(svc)
	group := router.Group("/account", h.Available)
	group.POST("/register", h.Register)
	group.POST("/password-reset", h.RequestPasswordReset)
	group.POST("/password", h.SetPassword)
	group.POST("/login", h.Login)
	group.POST("/logout", h.Logout)
	group.GET("/providers", h.Providers)
	group.GET("/oauth/:provider/start", h.StartOAuth)
	group.GET("/oauth/:provider/callback", h.OAuthCallback)

	signedIn := group.Group("", h.RequireSession)
	signedIn.GET("", h.Get)
	signedIn.PUT("/newsletter", h.SetNewsletter)
	signedIn.PUT("/profile", h.SetProfile)
	signedIn.PUT("/password", h.ChangePassword)
	signedIn.POST("/email", h.ChangeEmail)
	signedIn.DELETE("/email", h.CancelEmail)
	signedIn.POST("/email/confirm", h.ConfirmEmail)
	signedIn.POST("/identities/:provider", h.StartLink)
	signedIn.DELETE("/identities/:provider", h.Unlink)
	signedIn.GET("/export", h.Export)
	signedIn.DELETE("", h.Delete)
}
