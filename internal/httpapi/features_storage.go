package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"phleet/internal/agentproto"
	"phleet/internal/engines"
	"phleet/internal/model"
	"phleet/internal/secrets"
)

// ---- Enforced per-addon quotas ----

func (s *Server) addonWriteBlocked(a model.Addon) bool {
	if a.SizeLimitMB <= 0 {
		return false
	}
	mode, err := s.st.GetAddonQuotaMode(a.ID)
	if err != nil || mode != "readonly" {
		return false
	}
	return a.DataUsedMB >= int64(a.SizeLimitMB)
}

func (s *Server) handleSetAddonQuotaMode(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.GetAddon(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	var body struct {
		Mode        string `json:"mode"` // advisory | readonly
		SizeLimitMB *int   `json:"sizeLimitMB"`
	}
	if err := readJSON(r, &body, 16<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	mode := strings.ToLower(strings.TrimSpace(body.Mode))
	if mode != "advisory" && mode != "readonly" {
		apiErr(w, 400, errors.New("mode must be advisory or readonly"))
		return
	}
	if err := s.st.SetAddonQuotaMode(a.ID, mode); err != nil {
		apiErr(w, 500, err)
		return
	}
	_ = s.st.AddEvent("ui", "addon.quota_mode", a.ID, mode)
	writeJSON(w, 200, map[string]any{"ok": true, "mode": mode, "blocked": s.addonWriteBlocked(a)})
}

// ---- Cross-phone S3 bucket mirroring ----

func (s *Server) mirrorArchivePath(addonID, mirrorID string) string {
	return filepath.Join(s.cfg.DataDir, "mirrors", addonID, mirrorID+".tar.gz.enc")
}

func (s *Server) handleMirrorAddon(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.GetAddon(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	if a.Kind != engines.KindObjectStore {
		apiErr(w, 400, errors.New("bucket mirroring is supported for object storage (rclone) addons"))
		return
	}
	var body struct {
		TargetServer string `json:"targetServer"`
	}
	if err := readJSON(r, &body, 16<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	target := strings.TrimSpace(body.TargetServer)
	if target == "" || target == a.PinnedServer {
		apiErr(w, 400, errors.New("choose a different phone for the mirror"))
		return
	}
	if !s.hub.Online(a.PinnedServer) || !s.hub.Online(target) {
		apiErr(w, 409, errors.New("both primary and mirror phones must be online"))
		return
	}
	mirrorID := uuid.NewString()
	_ = s.st.SetAddonMirror(a.ID, target, "syncing", time.Now().Unix())
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		transferPath := "/api/addons/" + a.ID + "/mirror/" + mirrorID
		if _, err := s.hub.Call(ctx, a.PinnedServer, agentproto.TypeAddonMirror, agentproto.AddonMirrorRequest{
			AddonID: a.ID, Slug: a.Slug, DataDir: a.DataDir, BackupID: mirrorID,
			Mode: "export", TransferPath: transferPath,
		}); err != nil {
			_ = s.st.SetAddonMirror(a.ID, target, "failed: "+err.Error(), time.Now().Unix())
			return
		}
		archive := s.mirrorArchivePath(a.ID, mirrorID)
		defer os.Remove(archive)
		if _, err := s.hub.Call(ctx, target, agentproto.TypeAddonMirror, agentproto.AddonMirrorRequest{
			AddonID: a.ID, Slug: a.Slug, BackupID: mirrorID,
			Mode: "import", TransferPath: transferPath,
		}); err != nil {
			_ = s.st.SetAddonMirror(a.ID, target, "failed: "+err.Error(), time.Now().Unix())
			return
		}
		_ = s.st.SetAddonMirror(a.ID, target, "synced", time.Now().Unix())
		_ = s.st.AddEvent("system", "addon.mirror_ok", a.ID, "mirrored to "+target)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "mirrorId": mirrorID, "targetServer": target})
}

func (s *Server) handleMirrorTransferUpload(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.GetAddon(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	if !s.agentHTTPAuthed(r) {
		apiErr(w, 401, errors.New("unauthorized"))
		return
	}
	dest := s.mirrorArchivePath(a.ID, r.PathValue("mirrorId"))
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		apiErr(w, 500, err)
		return
	}
	part := dest + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	n, err := io.Copy(f, io.LimitReader(r.Body, maxBackupBytes+1))
	_ = f.Close()
	if err != nil || n == 0 || n > maxBackupBytes {
		_ = os.Remove(part)
		apiErr(w, 400, errors.New("invalid mirror upload"))
		return
	}
	_, err = secrets.EncryptFile(s.cfg.SessionKey, part, dest)
	_ = os.Remove(part)
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "bytes": n})
}

func (s *Server) handleMirrorTransferDownload(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.GetAddon(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	if !s.agentHTTPAuthed(r) {
		apiErr(w, 401, errors.New("unauthorized"))
		return
	}
	src := s.mirrorArchivePath(a.ID, r.PathValue("mirrorId"))
	f, err := os.Open(src)
	if err != nil {
		apiErr(w, 404, errors.New("mirror archive missing"))
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(200)
	_ = secrets.DecryptTo(s.cfg.SessionKey, f, w)
}

// ---- Visual DB explorer & saved queries ----

var sqlIdentRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

func (s *Server) runAddonConsoleInput(ctx context.Context, a model.Addon, input string) (agentproto.ExecResponse, error) {
	creds, err := s.decryptAddonCreds(a)
	if err != nil {
		return agentproto.ExecResponse{}, err
	}
	client := engines.ClientCommand(a.Engine, addonParams(a, creds))
	if client == "" {
		return agentproto.ExecResponse{}, errors.New("this engine has no console client")
	}
	b64 := base64.StdEncoding.EncodeToString([]byte(input))
	cmd := fmt.Sprintf("printf %%s %s | base64 -d | %s", shellQuote(b64), client)
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	env, err := s.hub.Call(cctx, a.PinnedServer, agentproto.TypeExec, agentproto.ExecRequest{Command: cmd, TimeoutSec: 25})
	if err != nil {
		return agentproto.ExecResponse{}, err
	}
	var res agentproto.ExecResponse
	_ = json.Unmarshal(env.Data, &res)
	return res, nil
}

func (s *Server) handleAddonSchema(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.GetAddon(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	var query string
	switch a.Engine {
	case "postgres":
		query = "SELECT table_name, column_name, data_type FROM information_schema.columns WHERE table_schema='public' ORDER BY table_name, ordinal_position;"
	case "mariadb":
		query = "SELECT table_name, column_name, data_type FROM information_schema.columns WHERE table_schema=DATABASE() ORDER BY table_name, ordinal_position;"
	case "sqlite":
		query = ".tables\n"
	default:
		apiErr(w, 400, errors.New("schema browser supports postgres, mariadb and sqlite"))
		return
	}
	res, err := s.runAddonConsoleInput(r.Context(), a, query)
	if err != nil {
		apiErr(w, 502, err)
		return
	}
	writeJSON(w, 200, map[string]any{"engine": a.Engine, "output": res.Output, "exitCode": res.ExitCode})
}

func (s *Server) handleAddonTableRows(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.GetAddon(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	table := strings.TrimSpace(r.PathValue("table"))
	if !sqlIdentRe.MatchString(table) {
		apiErr(w, 400, errors.New("invalid table name"))
		return
	}
	limit := 50
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 500 {
		limit = n
	}
	offset := 0
	if n, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && n >= 0 {
		offset = n
	}
	var query string
	switch a.Engine {
	case "postgres":
		query = fmt.Sprintf(`SELECT * FROM "%s" LIMIT %d OFFSET %d;`, table, limit, offset)
	case "mariadb":
		query = fmt.Sprintf("SELECT * FROM `%s` LIMIT %d OFFSET %d;", table, limit, offset)
	case "sqlite":
		query = fmt.Sprintf(`.headers on
.mode json
SELECT * FROM "%s" LIMIT %d OFFSET %d;`, table, limit, offset)
	default:
		apiErr(w, 400, errors.New("table browser supports postgres, mariadb and sqlite"))
		return
	}
	res, err := s.runAddonConsoleInput(r.Context(), a, query)
	if err != nil {
		apiErr(w, 502, err)
		return
	}
	_ = s.st.AddEvent("ui", "addon.browse", a.ID, table)
	writeJSON(w, 200, map[string]any{"table": table, "limit": limit, "offset": offset, "output": res.Output, "exitCode": res.ExitCode})
}

func (s *Server) handleListSavedQueries(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.GetAddon(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	list, err := s.st.ListSavedQueries(a.ID)
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"queries": list})
}

func (s *Server) handleCreateSavedQuery(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.GetAddon(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	var body struct {
		Name  string `json:"name"`
		Query string `json:"query"`
	}
	if err := readJSON(r, &body, 64<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	name := strings.TrimSpace(body.Name)
	query := strings.TrimSpace(body.Query)
	if name == "" || query == "" {
		apiErr(w, 400, errors.New("name and query are required"))
		return
	}
	q := model.SavedQuery{ID: uuid.NewString(), AddonID: a.ID, Name: name, Query: query, CreatedAt: time.Now().Unix()}
	if err := s.st.CreateSavedQuery(q); err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"query": q})
}

func (s *Server) handleDeleteSavedQuery(w http.ResponseWriter, r *http.Request) {
	a, err := s.st.GetAddon(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	if err := s.st.DeleteSavedQuery(a.ID, r.PathValue("queryId")); err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
