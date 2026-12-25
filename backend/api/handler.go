//go:build web

package api

import (
	"fmt"
	"net/http"
	"tinyrdm/backend/types"

	"github.com/gin-gonic/gin"
)

// Common request DTOs shared across multiple API endpoints.
type (
	nameReq struct {
		Name string `json:"name"`
	}

	serverReq struct {
		Server string `json:"server"`
	}

	serverDBReq struct {
		Server string `json:"server"`
		DB     int    `json:"db"`
	}

	batchSelectReq struct {
		Names  []string `json:"names"`
		Groups []string `json:"groups"`
	}
)

// handleCall wraps a no-argument service method returning types.JSResp into a Gin handler.
func handleCall(fn func() types.JSResp) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, fn())
	}
}

// bindJSON decodes the JSON request body into Req, invokes fn, and writes the returned types.JSResp as HTTP 200 JSON.
// On JSON binding failure it responds with HTTP 400 and a standard types.JSResp error payload.
func bindJSON[Req any](fn func(Req) types.JSResp) gin.HandlerFunc {
	return bindJSONWithContext(func(c *gin.Context, req Req) {
		c.JSON(http.StatusOK, fn(req))
	})
}

// bindJSONWithContext decodes the JSON request body into Req and delegates full response handling to fn.
// Useful for endpoints that bind JSON but return non-JSON responses (such as binary downloads).
func bindJSONWithContext[Req any](fn func(*gin.Context, Req)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req Req
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, types.JSResp{Msg: "invalid request"})
			return
		}
		fn(c, req)
	}
}

// writeZipDownload writes a ZIP byte payload as an attachment download response.
func writeZipDownload(c *gin.Context, filename string, data []byte) {
	c.Header("Content-Disposition", "attachment; filename="+filename)
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Length", fmt.Sprintf("%d", len(data)))
	c.Data(http.StatusOK, "application/zip", data)
}
