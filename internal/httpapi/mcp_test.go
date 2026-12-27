package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMCPAuthAndToolsList(t *testing.T) {
	s := testServer(t)

	// Unauthenticated request rejected.
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.handleMCP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthed /mcp = %d, want 401", rec.Code)
	}

	// Admin token sees read + write tools.
	req = httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminToken)
	rec = httptest.NewRecorder()
	s.handleMCP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("authed /mcp = %d, want 200", rec.Code)
	}
	var resp struct {
		Result struct {
			Tools []mcpTool `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Result.Tools) != 6 {
		t.Fatalf("admin tools = %d, want 6", len(resp.Result.Tools))
	}

	// Viewer role sees only read-only tools.
	if v := mcpToolsForRole("viewer"); len(v) != 3 {
		t.Fatalf("viewer tools = %d, want 3", len(v))
	}
}
