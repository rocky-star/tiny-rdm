//go:build web

package api

import (
	"tinyrdm/backend/services"

	"github.com/gin-gonic/gin"
)

func registerPreferencesRoutes(rg *gin.RouterGroup) {
	g := rg.Group("/preferences")
	pref := services.Preferences()

	g.GET("/get", handleCall(pref.GetPreferences))
	g.POST("/set", bindJSON(pref.SetPreferences))
	g.POST("/update", bindJSON(pref.UpdatePreferences))
	g.POST("/restore", handleCall(pref.RestorePreferences))
	g.GET("/font-list", handleCall(pref.GetFontList))
	g.GET("/buildin-decoder", handleCall(pref.GetBuildInDecoder))
	g.POST("/test-decoder", bindJSON(pref.TestDecoder))
	g.GET("/check-update", handleCall(pref.CheckForUpdate))
}
