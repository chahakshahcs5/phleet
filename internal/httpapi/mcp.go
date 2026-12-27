package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"

	"phleet/internal/config"
)

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type mcpResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *mcpError `json:"error,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func mcpToolsForRole(role string) []mcpTool {
	tools := []mcpTool{
		{
			Name:        "list_servers",
			Description: "List registered Android phones with online status and latest metrics.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "list_projects",
			Description: "List deployed projects, stacks, and their placements.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "list_alerts",
			Description: "List firing and recent alerts across the fleet.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
	if role == "admin" || role == "deployer" {
		for _, act := range []struct{ name, desc string }{
			{"start_project", "Start a project or stack by ID."},
			{"stop_project", "Stop a project or stack by ID."},
			{"restart_project", "Restart a project or stack by ID."},
		} {
			tools = append(tools, mcpTool{
				Name:        act.name,
				Description: act.desc,
				InputSchema: map[string]any{
					"type":       "object",
					"required":   []string{"projectId"},
					"properties": map[string]any{"projectId": map[string]any{"type": "string"}},
				},
			})
		}
	}
	return tools
}

// handleMCP exposes a minimal Streamable-HTTP JSON-RPC 2.0 MCP endpoint
// authenticated with existing scoped panel tokens (viewer/deployer/admin).
func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	role := s.panelRole(r)
	if role == "" {
		apiErr(w, http.StatusUnauthorized, fmt.Errorf("authorization required"))
		return
	}
	var req mcpRequest
	if err := readJSON(r, &req, 256<<10); err != nil {
		writeJSON(w, http.StatusOK, mcpResponse{
			JSONRPC: "2.0",
			Error:   &mcpError{Code: -32700, Message: "parse error: " + err.Error()},
		})
		return
	}
	switch req.Method {
	case "initialize":
		writeJSON(w, http.StatusOK, mcpResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "phleet", "version": config.Version},
			},
		})
	case "notifications/initialized":
		w.WriteHeader(http.StatusAccepted)
	case "tools/list":
		writeJSON(w, http.StatusOK, mcpResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": mcpToolsForRole(role)},
		})
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			writeJSON(w, http.StatusOK, mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: &mcpError{Code: -32602, Message: "invalid params"}})
			return
		}
		out, err := s.callMCPTool(r, role, params.Name, params.Arguments)
		if err != nil {
			writeJSON(w, http.StatusOK, mcpResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"isError": true,
					"content": []map[string]any{{"type": "text", "text": err.Error()}},
				},
			})
			return
		}
		raw, _ := json.MarshalIndent(out, "", "  ")
		writeJSON(w, http.StatusOK, mcpResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": string(raw)}},
			},
		})
	default:
		writeJSON(w, http.StatusOK, mcpResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &mcpError{Code: -32601, Message: "method not found: " + req.Method},
		})
	}
}

func (s *Server) callMCPTool(r *http.Request, role, name string, args map[string]any) (any, error) {
	switch name {
	case "list_servers":
		servers, err := s.st.ListServers()
		if err != nil {
			return nil, err
		}
		type item struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Online bool   `json:"online"`
			Arch   string `json:"arch"`
			Status string `json:"status"`
		}
		out := make([]item, 0, len(servers))
		for _, srv := range servers {
			out = append(out, item{ID: srv.ID, Name: srv.Name, Online: s.hub.Online(srv.ID), Arch: srv.Arch, Status: srv.Status})
		}
		return out, nil
	case "list_projects":
		projects, err := s.st.ListProjects()
		if err != nil {
			return nil, err
		}
		type item struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Slug     string `json:"slug"`
			Kind     string `json:"kind"`
			Hostname string `json:"hostname"`
		}
		out := make([]item, 0, len(projects))
		for _, p := range projects {
			host := p.Hostname
			if p.CustomHostname != "" {
				host = p.CustomHostname
			}
			out = append(out, item{ID: p.ID, Name: p.Name, Slug: p.Slug, Kind: p.Kind, Hostname: host})
		}
		return out, nil
	case "list_alerts":
		alerts, err := s.st.ListAlerts(false, 100)
		if err != nil {
			return nil, err
		}
		return alerts, nil
	case "start_project", "stop_project", "restart_project":
		if role != "admin" && role != "deployer" {
			return nil, fmt.Errorf("role %q cannot execute %s", role, name)
		}
		id, _ := args["projectId"].(string)
		if id == "" {
			return nil, fmt.Errorf("projectId is required")
		}
		action := name[:len(name)-len("_project")]
		_ = s.st.AddEvent("mcp", "project."+action, id, "via /mcp")
		req := r.Clone(r.Context())
		req.SetPathValue("id", id)
		rec := httptest.NewRecorder()
		s.handleProjectAction(action)(rec, req)
		var out any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			return nil, fmt.Errorf("action failed (HTTP %d)", rec.Code)
		}
		if rec.Code >= 400 {
			return nil, fmt.Errorf("%v", out)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}
