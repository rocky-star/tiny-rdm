//go:build web

package api

import (
	"tinyrdm/backend/services"
	"tinyrdm/backend/types"

	"github.com/gin-gonic/gin"
)

type (
	scanKeysReq struct {
		Server     string `json:"server"`
		DB         int    `json:"db"`
		Match      string `json:"match"`
		KeyType    string `json:"keyType"`
		ExactMatch bool   `json:"exactMatch"`
	}

	convertValueReq struct {
		Value      any    `json:"value"`
		Decode     string `json:"decode"`
		Format     string `json:"format"`
		SessionKey string `json:"sessionKey"`
	}

	addHashFieldReq struct {
		Server     string `json:"server"`
		DB         int    `json:"db"`
		Key        any    `json:"key"`
		Action     int    `json:"action"`
		FieldItems []any  `json:"fieldItems"`
	}

	addListItemReq struct {
		Server string `json:"server"`
		DB     int    `json:"db"`
		Key    any    `json:"key"`
		Action int    `json:"action"`
		Items  []any  `json:"items"`
	}

	setSetItemReq struct {
		Server  string `json:"server"`
		DB      int    `json:"db"`
		Key     any    `json:"key"`
		Remove  bool   `json:"remove"`
		Members []any  `json:"members"`
	}

	addZSetValueReq struct {
		Server     string             `json:"server"`
		DB         int                `json:"db"`
		Key        any                `json:"key"`
		Action     int                `json:"action"`
		ValueScore map[string]float64 `json:"valueScore"`
	}

	addStreamValueReq struct {
		Server     string `json:"server"`
		DB         int    `json:"db"`
		Key        any    `json:"key"`
		ID         string `json:"id"`
		FieldItems []any  `json:"fieldItems"`
	}

	removeStreamValuesReq struct {
		Server string   `json:"server"`
		DB     int      `json:"db"`
		Key    any      `json:"key"`
		IDs    []string `json:"ids"`
	}

	setKeyTTLReq struct {
		Server string `json:"server"`
		DB     int    `json:"db"`
		Key    any    `json:"key"`
		TTL    int64  `json:"ttl"`
	}

	batchSetTTLReq struct {
		Server   string `json:"server"`
		DB       int    `json:"db"`
		Keys     []any  `json:"keys"`
		TTL      int64  `json:"ttl"`
		SerialNo string `json:"serialNo"`
	}

	deleteKeyReq struct {
		Server string `json:"server"`
		DB     int    `json:"db"`
		Key    any    `json:"key"`
		Async  bool   `json:"async"`
	}

	deleteKeysReq struct {
		Server   string `json:"server"`
		DB       int    `json:"db"`
		Keys     []any  `json:"keys"`
		SerialNo string `json:"serialNo"`
	}

	deleteKeysByPatternReq struct {
		Server  string `json:"server"`
		DB      int    `json:"db"`
		Pattern string `json:"pattern"`
	}

	renameKeyReq struct {
		Server string `json:"server"`
		DB     int    `json:"db"`
		Key    string `json:"key"`
		NewKey string `json:"newKey"`
	}

	exportKeyReq struct {
		Server        string `json:"server"`
		DB            int    `json:"db"`
		Keys          []any  `json:"keys"`
		Path          string `json:"path"`
		IncludeExpire bool   `json:"includeExpire"`
	}

	importCSVReq struct {
		Server   string `json:"server"`
		DB       int    `json:"db"`
		Path     string `json:"path"`
		Conflict int    `json:"conflict"`
		TTL      int64  `json:"ttl"`
	}

	flushDBReq struct {
		Server string `json:"server"`
		DB     int    `json:"db"`
		Async  bool   `json:"async"`
	}

	slowLogsReq struct {
		Server string `json:"server"`
		Num    int64  `json:"num"`
	}

	cmdHistoryReq struct {
		PageNo   int `json:"pageNo"`
		PageSize int `json:"pageSize"`
	}
)

func registerBrowserRoutes(rg *gin.RouterGroup) {
	g := rg.Group("/browser")
	browser := services.Browser()

	g.POST("/open-connection", bindJSON(func(req nameReq) types.JSResp {
		return browser.OpenConnection(req.Name)
	}))
	g.POST("/close-connection", bindJSON(func(req nameReq) types.JSResp {
		return browser.CloseConnection(req.Name)
	}))
	g.POST("/open-database", bindJSON(func(req serverDBReq) types.JSResp {
		return browser.OpenDatabase(req.Server, req.DB)
	}))
	g.POST("/server-info", bindJSON(func(req nameReq) types.JSResp {
		return browser.ServerInfo(req.Name)
	}))

	g.POST("/load-next-keys", bindJSON(func(req scanKeysReq) types.JSResp {
		return browser.LoadNextKeys(req.Server, req.DB, req.Match, req.KeyType, req.ExactMatch)
	}))
	g.POST("/load-next-all-keys", bindJSON(func(req scanKeysReq) types.JSResp {
		return browser.LoadNextAllKeys(req.Server, req.DB, req.Match, req.KeyType, req.ExactMatch)
	}))
	g.POST("/load-all-keys", bindJSON(func(req scanKeysReq) types.JSResp {
		return browser.LoadAllKeys(req.Server, req.DB, req.Match, req.KeyType, req.ExactMatch)
	}))

	g.POST("/get-key-type", bindJSON(browser.GetKeyType))
	g.POST("/get-key-summary", bindJSON(browser.GetKeySummary))
	g.POST("/get-key-detail", bindJSON(browser.GetKeyDetail))
	g.POST("/convert-value", bindJSON(func(req convertValueReq) types.JSResp {
		return browser.ConvertValueWithSession(req.Value, req.Decode, req.Format, req.SessionKey)
	}))
	g.POST("/set-key-value", bindJSON(browser.SetKeyValue))

	g.POST("/get-hash-value", bindJSON(browser.GetHashValue))
	g.POST("/set-hash-value", bindJSON(browser.SetHashValue))
	g.POST("/add-hash-field", bindJSON(func(req addHashFieldReq) types.JSResp {
		return browser.AddHashField(req.Server, req.DB, req.Key, req.Action, req.FieldItems)
	}))

	g.POST("/add-list-item", bindJSON(func(req addListItemReq) types.JSResp {
		return browser.AddListItem(req.Server, req.DB, req.Key, req.Action, req.Items)
	}))
	g.POST("/set-list-item", bindJSON(browser.SetListItem))

	g.POST("/set-set-item", bindJSON(func(req setSetItemReq) types.JSResp {
		return browser.SetSetItem(req.Server, req.DB, req.Key, req.Remove, req.Members)
	}))
	g.POST("/update-set-item", bindJSON(browser.UpdateSetItem))

	g.POST("/update-zset-value", bindJSON(browser.UpdateZSetValue))
	g.POST("/add-zset-value", bindJSON(func(req addZSetValueReq) types.JSResp {
		return browser.AddZSetValue(req.Server, req.DB, req.Key, req.Action, req.ValueScore)
	}))

	g.POST("/add-stream-value", bindJSON(func(req addStreamValueReq) types.JSResp {
		return browser.AddStreamValue(req.Server, req.DB, req.Key, req.ID, req.FieldItems)
	}))
	g.POST("/remove-stream-values", bindJSON(func(req removeStreamValuesReq) types.JSResp {
		return browser.RemoveStreamValues(req.Server, req.DB, req.Key, req.IDs)
	}))

	g.POST("/set-key-ttl", bindJSON(func(req setKeyTTLReq) types.JSResp {
		return browser.SetKeyTTL(req.Server, req.DB, req.Key, req.TTL)
	}))
	g.POST("/batch-set-ttl", bindJSON(func(req batchSetTTLReq) types.JSResp {
		return browser.BatchSetTTL(req.Server, req.DB, req.Keys, req.TTL, req.SerialNo)
	}))

	g.POST("/delete-key", bindJSON(func(req deleteKeyReq) types.JSResp {
		return browser.DeleteKey(req.Server, req.DB, req.Key, req.Async)
	}))
	g.POST("/delete-keys", bindJSON(func(req deleteKeysReq) types.JSResp {
		return browser.DeleteKeys(req.Server, req.DB, req.Keys, req.SerialNo)
	}))
	g.POST("/delete-keys-by-pattern", bindJSON(func(req deleteKeysByPatternReq) types.JSResp {
		return browser.DeleteKeysByPattern(req.Server, req.DB, req.Pattern)
	}))
	g.POST("/rename-key", bindJSON(func(req renameKeyReq) types.JSResp {
		return browser.RenameKey(req.Server, req.DB, req.Key, req.NewKey)
	}))

	g.POST("/export-key", bindJSON(func(req exportKeyReq) types.JSResp {
		return browser.ExportKey(req.Server, req.DB, req.Keys, req.Path, req.IncludeExpire)
	}))
	g.POST("/import-csv", bindJSON(func(req importCSVReq) types.JSResp {
		return browser.ImportCSV(req.Server, req.DB, req.Path, req.Conflict, req.TTL)
	}))
	g.POST("/flush-db", bindJSON(func(req flushDBReq) types.JSResp {
		return browser.FlushDB(req.Server, req.DB, req.Async)
	}))

	g.POST("/get-slow-logs", bindJSON(func(req slowLogsReq) types.JSResp {
		return browser.GetSlowLogs(req.Server, req.Num)
	}))
	g.POST("/get-client-list", bindJSON(func(req serverReq) types.JSResp {
		return browser.GetClientList(req.Server)
	}))
	g.POST("/get-cmd-history", bindJSON(func(req cmdHistoryReq) types.JSResp {
		if req.PageSize <= 0 {
			req.PageSize = 50
		}
		return browser.GetCmdHistory(req.PageNo, req.PageSize)
	}))
	g.POST("/clean-cmd-history", handleCall(browser.CleanCmdHistory))
}
