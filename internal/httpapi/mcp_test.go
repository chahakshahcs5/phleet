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
	if len(resp.Result.Tools) != 13 {
		t.Fatalf("admin tools = %d, want 13", len(resp.Result.Tools))
	}

	// Deployer sees read + deploy/lifecycle tools.
	if d := mcpToolsForRole("deployer"); len(d) != 9 {
		t.Fatalf("deployer tools = %d, want 9", len(d))
	}

	// Viewer role sees only read-only tools.
	if v := mcpToolsForRole("viewer"); len(v) != 5 {
		t.Fatalf("viewer tools = %d, want 5", len(v))
	}
}
