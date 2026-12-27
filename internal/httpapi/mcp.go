package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"phleet/internal/agentproto"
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
		{
			Name:        "list_deployments",
			Description: "List recent deployments for a project.",
			InputSchema: map[string]any{
				"type":       "object",
				"required":   []string{"projectId"},
				"properties": map[string]any{"projectId": map[string]any{"type": "string"}},
			},
		},
		{
			Name:        "fleet_diagnostics",
			Description: "Return a redacted summary of control-plane health, servers, alerts, and addon status.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
	if role == "admin" || role == "deployer" {
		for _, act := range []struct{ name, desc string }{
			{"start_project", "Start a project or stack by ID."},
			{"stop_project", "Stop a project or stack by ID."},
			{"restart_project", "Restart a project or stack by ID."},
			{"deploy_project", "Trigger a deployment for a project (optional ref)."},
		} {
			props := map[string]any{"projectId": map[string]any{"type": "string"}}
			if act.name == "deploy_project" {
				props["ref"] = map[string]any{"type": "string"}
			}
			tools = append(tools, mcpTool{
				Name:        act.name,
				Description: act.desc,
				InputSchema: map[string]any{"type": "object", "required": []string{"projectId"}, "properties": props},
			})
		}
	}
	if role == "admin" {
		tools = append(tools,
			mcpTool{
				Name:        "tail_logs",
				Description: "Tail secret-scrubbed logs for a project.",
				InputSchema: map[string]any{
					"type":       "object",
					"required":   []string{"projectId"},
					"properties": map[string]any{"projectId": map[string]any{"type": "string"}, "q": map[string]any{"type": "string"}},
				},
			},
			mcpTool{
				Name:        "run_task",
				Description: "Run a scheduled cron task immediately by ID.",
				InputSchema: map[string]any{
					"type":       "object",
					"required":   []string{"taskId"},
					"properties": map[string]any{"taskId": map[string]any{"type": "string"}},
				},
			},
			mcpTool{
				Name:        "create_backup",
				Description: "Create an encrypted backup for an addon database/service.",
				InputSchema: map[string]any{
					"type":       "object",
					"required":   []string{"addonId"},
					"properties": map[string]any{"addonId": map[string]any{"type": "string"}},
				},
			},
			mcpTool{
				Name:        "run_drill",
				Description: "Run a non-destructive restore-readiness drill for an addon.",
				InputSchema: map[string]any{
					"type":       "object",
					"required":   []string{"addonId"},
					"properties": map[string]any{"addonId": map[string]any{"type": "string"}},
				},
			},
		)
	}
	return tools
}

// handleMCP exposes a Streamable-HTTP JSON-RPC 2.0 MCP endpoint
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
			if !s.userCanAccessProject(r, p.ID) {
				continue
			}
			host := p.Hostname
			if p.CustomHostname != "" {
				host = p.CustomHostname
			}
			out = append(out, item{ID: p.ID, Name: p.Name, Slug: p.Slug, Kind: p.Kind, Hostname: host})
		}
		return out, nil
	case "list_alerts":
		return s.st.ListAlerts(false, 100)
	case "list_deployments":
		id, _ := args["projectId"].(string)
		if id == "" {
			return nil, errors.New("projectId is required")
		}
		return s.st.ListDeployments(id, 20)
	case "fleet_diagnostics":
		servers, metrics, _ := s.st.Stats()
		active, _ := s.st.CountActiveAlerts()
		return map[string]any{
			"version":      config.Version,
			"uptimeSec":    int64(time.Since(s.started).Seconds()),
			"agentsOnline": s.hub.Count(),
			"servers":      servers,
			"metricRows":   metrics,
			"activeAlerts": active,
		}, nil
	case "start_project", "stop_project", "restart_project":
		if role != "admin" && role != "deployer" {
			return nil, fmt.Errorf("role %q cannot execute %s", role, name)
		}
		id, _ := args["projectId"].(string)
		if id == "" {
			return nil, fmt.Errorf("projectId is required")
		}
		action := name[:len(name)-len("_project")]
		return s.executeProjectAction(r.Context(), id, action, "mcp")
	case "deploy_project":
		if role != "admin" && role != "deployer" {
			return nil, fmt.Errorf("role %q cannot execute %s", role, name)
		}
		id, _ := args["projectId"].(string)
		ref, _ := args["ref"].(string)
		p, err := s.st.GetProject(id)
		if err != nil {
			return nil, err
		}
		n, err := s.deployAtRef(p, ref)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "deployments": n}, nil
	case "tail_logs":
		if role != "admin" {
			return nil, errors.New("admin role required")
		}
		id, _ := args["projectId"].(string)
		q, _ := args["q"].(string)
		p, err := s.st.GetProject(id)
		if err != nil {
			return nil, err
		}
		pls, _ := s.st.ListProjectPlacements(p.ID)
		for _, pl := range pls {
			if !s.hub.Online(pl.ServerID) {
				continue
			}
			res, err := s.fetchAppLog(r.Context(), pl.ServerID, p.Slug, 0, false)
			if err != nil {
				return nil, err
			}
			text := maskSecrets(string(res.Data), s.projectSecretValues(p.ID))
			if q != "" {
				text = filterLogLines(text, q, false)
			}
			return map[string]any{"serverId": pl.ServerID, "logs": text}, nil
		}
		return nil, errors.New("no online replica for project")
	case "run_task":
		if role != "admin" {
			return nil, errors.New("admin role required")
		}
		id, _ := args["taskId"].(string)
		t, err := s.st.GetTask(id)
		if err != nil {
			return nil, err
		}
		if !s.hub.Online(t.ServerID) {
			return nil, errors.New("task phone is offline")
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		if _, err := s.hub.Call(ctx, t.ServerID, agentproto.TypeTaskRun, agentproto.TaskRunRequest{TaskID: t.ID}); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "taskId": t.ID}, nil
	case "create_backup":
		if role != "admin" {
			return nil, errors.New("admin role required")
		}
		id, _ := args["addonId"].(string)
		a, err := s.st.GetAddon(id)
		if err != nil {
			return nil, err
		}
		b, err := s.startAddonBackup(a)
		if err != nil {
			return nil, err
		}
		return b, nil
	case "run_drill":
		if role != "admin" {
			return nil, errors.New("admin role required")
		}
		id, _ := args["addonId"].(string)
		a, err := s.st.GetAddon(id)
		if err != nil {
			return nil, err
		}
		backups, err := s.st.ListBackups(a.ID, 1)
		if err != nil || len(backups) == 0 || backups[0].Status != "complete" {
			return nil, errors.New("addon has no complete backup")
		}
		drill, ok := s.startDrill(a, backups[0], "mcp")
		if !ok {
			return nil, errors.New("a drill is already running")
		}
		return drill, nil
	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}
