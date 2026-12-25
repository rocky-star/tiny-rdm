//go:build web

package api

import (
	"tinyrdm/backend/services"
	"tinyrdm/backend/types"

	"github.com/gin-gonic/gin"
)

type exportLogReq struct {
	Logs []string `json:"logs"`
}

func registerMonitorRoutes(rg *gin.RouterGroup) {
	g := rg.Group("/monitor")
	monitor := services.Monitor()

	g.POST("/start", bindJSON(func(req serverReq) types.JSResp {
		return monitor.StartMonitor(req.Server)
	}))
	g.POST("/stop", bindJSON(func(req serverReq) types.JSResp {
		return monitor.StopMonitor(req.Server)
	}))
	g.POST("/export-log", bindJSON(func(req exportLogReq) types.JSResp {
		return monitor.ExportLog(req.Logs)
	}))
}
