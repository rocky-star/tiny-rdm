//go:build web

package api

import (
	"tinyrdm/backend/services"
	"tinyrdm/backend/types"

	"github.com/gin-gonic/gin"
)

type publishReq struct {
	Server  string `json:"server"`
	Channel string `json:"channel"`
	Payload string `json:"payload"`
}

func registerPubsubRoutes(rg *gin.RouterGroup) {
	g := rg.Group("/pubsub")
	pubsub := services.Pubsub()

	g.POST("/publish", bindJSON(func(req publishReq) types.JSResp {
		return pubsub.Publish(req.Server, req.Channel, req.Payload)
	}))
	g.POST("/subscribe", bindJSON(func(req serverReq) types.JSResp {
		return pubsub.StartSubscribe(req.Server)
	}))
	g.POST("/unsubscribe", bindJSON(func(req serverReq) types.JSResp {
		return pubsub.StopSubscribe(req.Server)
	}))
}
