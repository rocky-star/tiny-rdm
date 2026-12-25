//go:build web

package api

import (
	"io"
	"net/http"
	"tinyrdm/backend/services"
	"tinyrdm/backend/types"

	"github.com/gin-gonic/gin"
)

type (
	saveConnectionReq struct {
		Name  string                 `json:"name"`
		Param types.ConnectionConfig `json:"param"`
	}

	saveSortedConnectionReq struct {
		Conns []types.Connection `json:"conns"`
	}

	renameGroupReq struct {
		Name    string `json:"name"`
		NewName string `json:"newName"`
	}

	saveLastDBReq struct {
		Name string `json:"name"`
		DB   int    `json:"db"`
	}

	saveRefreshIntervalReq struct {
		Name     string `json:"name"`
		Interval int    `json:"interval"`
	}

	parseURLReq struct {
		URL string `json:"url"`
	}
)

func registerConnectionRoutes(rg *gin.RouterGroup) {
	g := rg.Group("/connection")
	conn := services.Connection()

	g.GET("/list", handleCall(conn.ListConnection))
	g.GET("/get", func(c *gin.Context) {
		c.JSON(http.StatusOK, conn.GetConnection(c.Query("name")))
	})
	g.POST("/save", bindJSON(func(req saveConnectionReq) types.JSResp {
		return conn.SaveConnection(req.Name, req.Param)
	}))
	g.POST("/save-sorted", bindJSON(func(req saveSortedConnectionReq) types.JSResp {
		return conn.SaveSortedConnection(req.Conns)
	}))
	g.POST("/test", bindJSON(conn.TestConnection))
	g.DELETE("/delete", func(c *gin.Context) {
		c.JSON(http.StatusOK, conn.DeleteConnection(c.Query("name")))
	})
	g.POST("/batch-delete", bindJSON(func(req batchSelectReq) types.JSResp {
		return conn.DeleteConnections(req.Names, req.Groups)
	}))

	g.POST("/group/create", bindJSON(func(req nameReq) types.JSResp {
		return conn.CreateGroup(req.Name)
	}))
	g.POST("/group/rename", bindJSON(func(req renameGroupReq) types.JSResp {
		return conn.RenameGroup(req.Name, req.NewName)
	}))
	g.DELETE("/group/delete", func(c *gin.Context) {
		c.JSON(http.StatusOK, conn.DeleteGroup(c.Query("name"), c.Query("includeConn") == "true"))
	})

	g.POST("/save-last-db", bindJSON(func(req saveLastDBReq) types.JSResp {
		return conn.SaveLastDB(req.Name, req.DB)
	}))
	g.POST("/save-refresh-interval", bindJSON(func(req saveRefreshIntervalReq) types.JSResp {
		return conn.SaveRefreshInterval(req.Name, req.Interval)
	}))

	g.POST("/export", handleCall(conn.ExportConnections))
	g.POST("/import", handleCall(conn.ImportConnections))

	// Web-specific: download connections as zip file
	g.GET("/export-download", func(c *gin.Context) {
		data, filename, err := conn.ExportConnectionsToBytes()
		if err != nil {
			c.JSON(http.StatusInternalServerError, types.JSResp{Msg: "export failed"})
			return
		}
		writeZipDownload(c, filename, data)
	})

	// Web-specific: download selected connections as zip file
	g.POST("/export-selected-download", bindJSONWithContext(func(c *gin.Context, req batchSelectReq) {
		data, filename, err := conn.ExportSelectedConnectionsToBytes(req.Names, req.Groups)
		if err != nil {
			c.JSON(http.StatusInternalServerError, types.JSResp{Msg: err.Error()})
			return
		}
		writeZipDownload(c, filename, data)
	}))

	// Web-specific: import connections from uploaded zip file
	g.POST("/import-upload", func(c *gin.Context) {
		file, err := c.FormFile("file")
		if err != nil {
			c.JSON(http.StatusBadRequest, types.JSResp{Msg: "invalid file"})
			return
		}
		src, err := file.Open()
		if err != nil {
			c.JSON(http.StatusInternalServerError, types.JSResp{Msg: "failed to read file"})
			return
		}
		defer src.Close()

		data, err := io.ReadAll(src)
		if err != nil {
			c.JSON(http.StatusInternalServerError, types.JSResp{Msg: "failed to read file"})
			return
		}

		c.JSON(http.StatusOK, conn.ImportConnectionsFromBytes(data))
	})

	g.POST("/list-sentinel-masters", bindJSON(conn.ListSentinelMasters))
	g.POST("/parse-url", bindJSON(func(req parseURLReq) types.JSResp {
		return conn.ParseConnectURL(req.URL)
	}))
}
