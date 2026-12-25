//go:build web

package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"tinyrdm/backend/types"

	"github.com/gin-gonic/gin"
)

func newTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	return gin.New()
}

func TestHandleCall(t *testing.T) {
	r := newTestRouter()
	r.GET("/ping", handleCall(func() types.JSResp {
		return types.JSResp{Success: true, Data: "pong"}
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	var resp types.JSResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if !resp.Success || resp.Data != "pong" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestBindJSON(t *testing.T) {
	t.Run("binds struct payload", func(t *testing.T) {
		r := newTestRouter()
		r.POST("/item", bindJSON(func(req serverDBReq) types.JSResp {
			return types.JSResp{
				Success: true,
				Data: map[string]any{
					"server": req.Server,
					"db":     req.DB,
				},
			}
		}))

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/item", bytes.NewBufferString(`{"server":"local","db":3}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}
		var resp types.JSResp
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		data, ok := resp.Data.(map[string]any)
		if !resp.Success || !ok || data["server"] != "local" || data["db"] != float64(3) {
			t.Fatalf("unexpected response: %+v", resp)
		}
	})

	t.Run("binds map payload", func(t *testing.T) {
		r := newTestRouter()
		r.POST("/update", bindJSON(func(req map[string]any) types.JSResp {
			return types.JSResp{Success: true, Data: req["theme"]}
		}))

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/update", bytes.NewBufferString(`{"theme":"dark"}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}
		var resp types.JSResp
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if !resp.Success || resp.Data != "dark" {
			t.Fatalf("unexpected response: %+v", resp)
		}
	})

	t.Run("rejects malformed JSON without calling handler", func(t *testing.T) {
		called := false
		r := newTestRouter()
		r.POST("/item", bindJSON(func(req nameReq) types.JSResp {
			called = true
			return types.JSResp{Success: true}
		}))

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/item", bytes.NewBufferString(`{"name":`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)

		if called {
			t.Fatal("handler should not be invoked on invalid JSON")
		}
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400, got %d", rec.Code)
		}
		var resp types.JSResp
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.Success || resp.Msg != "invalid request" {
			t.Fatalf("unexpected error response: %+v", resp)
		}
	})
}

func TestBindJSONWithContextAndZipDownload(t *testing.T) {
	r := newTestRouter()
	r.POST("/download", bindJSONWithContext(func(c *gin.Context, req batchSelectReq) {
		writeZipDownload(c, "export.zip", []byte(req.Names[0]))
	}))

	t.Run("writes zip headers and body", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/download", bytes.NewBufferString(`{"names":["zip-bytes"]}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Disposition"); got != "attachment; filename=export.zip" {
			t.Fatalf("unexpected Content-Disposition: %q", got)
		}
		if got := rec.Header().Get("Content-Type"); got != "application/zip" {
			t.Fatalf("unexpected Content-Type: %q", got)
		}
		if got := rec.Header().Get("Content-Length"); got != "9" {
			t.Fatalf("unexpected Content-Length: %q", got)
		}
		if rec.Body.String() != "zip-bytes" {
			t.Fatalf("unexpected body: %q", rec.Body.String())
		}
	})

	t.Run("returns 400 on invalid JSON", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/download", bytes.NewBufferString(`not-json`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400, got %d", rec.Code)
		}
	})
}

func TestSetupRouterSmoke(t *testing.T) {
	r := SetupRouter()

	// Public route via handleCall
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/preferences/version", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200 for /api/preferences/version, got %d", rec.Code)
	}

	// Protected route (auth disabled by default in tests) rejects invalid JSON via bindJSON
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/browser/get-key-type", bytes.NewBufferString(`{invalid`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 for malformed JSON, got %d", rec.Code)
	}
}
