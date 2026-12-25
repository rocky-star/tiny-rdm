//go:build web

package api

import (
	"tinyrdm/backend/services"
	"tinyrdm/backend/types"

	"github.com/gin-gonic/gin"
)

func registerCLIRoutes(rg *gin.RouterGroup) {
	g := rg.Group("/cli")
	cli := services.Cli()

	g.POST("/start", bindJSON(func(req serverDBReq) types.JSResp {
		return cli.StartCli(req.Server, req.DB)
	}))
	g.POST("/close", bindJSON(func(req serverReq) types.JSResp {
		return cli.CloseCli(req.Server)
	}))

	// CLI input is handled via WebSocket - the frontend sends
	// {"event": "cmd:input:<server>", "data": "<command>"} over WS
}
