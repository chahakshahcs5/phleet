package httpapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"phleet/internal/agentproto"
	"phleet/internal/manifest"
	"phleet/internal/model"
	"phleet/internal/secrets"
)

// ---- Repo-driven manifest parser ----

func (s *Server) handleParseManifest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Format  string `json:"format"`
		Content string `json:"content"`
	}
	if err := readJSON(r, &body, 256<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	m, err := manifest.Parse(body.Format, body.Content)
	if err != nil {
		apiErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]any{"manifest": m})
}

// ---- Curated one-click starter templates ----

var starterTemplates = []model.Template{
	{
		ID:          "static-site",
		Name:        "Static Site / SPA",
		Category:    "frontend",
		Kind:        "static",
		Description: "Zero-runtime HTML/CSS/JS or Vite SPA served directly by the phone agent with SPA fallback.",
		Branch:      "main",
		BuildCmd:    "npm install --include=dev && npm run build",
		StaticDir:   "dist",
		HealthPath:  "/",
	},
	{
		ID:          "node-api",
		Name:        "Node.js API",
		Category:    "backend",
		Kind:        "app",
		Description: "Express/Fastify/Hono API server reading PORT from environment.",
		Branch:      "main",
		BuildCmd:    "npm ci --include=dev && npm run build",
		StartCmd:    "node dist/index.js",
		HealthPath:  "/health",
		Env:         map[string]string{"NODE_ENV": "production"},
	},
	{
		ID:          "python-fastapi",
		Name:        "Python FastAPI",
		Category:    "backend",
		Kind:        "app",
		Description: "FastAPI/Uvicorn service running inside Termux or Debian chroot.",
		Branch:      "main",
		BuildCmd:    "pip install -r requirements.txt",
		MigrateCmd:  "alembic upgrade head",
		StartCmd:    "uvicorn main:app --host 127.0.0.1 --port $PORT",
		HealthPath:  "/health",
	},
	{
		ID:          "go-service",
		Name:        "Go Web Service",
		Category:    "backend",
		Kind:        "app",
		Description: "Compiled Go HTTP binary with minimal RAM footprint on Android.",
		Branch:      "main",
		BuildCmd:    "go build -o ./server .",
		StartCmd:    "./server",
		HealthPath:  "/healthz",
	},
	{
		ID:          "node-postgres",
		Name:        "Full-Stack Node + PostgreSQL",
		Category:    "fullstack",
		Kind:        "app",
		Description: "Web service paired with a PostgreSQL addon and pre-start database migration.",
		Branch:      "main",
		BuildCmd:    "npm ci --include=dev && npm run build",
		MigrateCmd:  "npx prisma migrate deploy",
		StartCmd:    "node dist/index.js",
		HealthPath:  "/health",
		Addons:      []string{"postgres"},
	},
}

func (s *Server) handleListTemplates(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"templates": starterTemplates})
}

// ---- Project extra policy (migrateCmd, rate limit, IP allowlist, previews) ----

func (s *Server) handleGetProjectPolicy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.st.GetProject(id); err != nil {
		apiErr(w, 404, err)
		return
	}
	mig, rpm, allow, prev, pr, exp, err := s.st.GetProjectExtra(id)
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{
		"migrateCmd":      mig,
		"rateLimitRpm":    rpm,
		"ipAllowlist":     allow,
		"previewsEnabled": prev,
		"previewPr":       pr,
		"expiresAt":       exp,
	})
}

func (s *Server) handlePutProjectPolicy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.st.GetProject(id); err != nil {
		apiErr(w, 404, err)
		return
	}
	var body struct {
		MigrateCmd      *string `json:"migrateCmd"`
		RateLimitRPM    *int    `json:"rateLimitRpm"`
		IPAllowlist     *string `json:"ipAllowlist"`
		PreviewsEnabled *bool   `json:"previewsEnabled"`
	}
	if err := readJSON(r, &body, 64<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	mig, rpm, allow, prev, pr, exp, err := s.st.GetProjectExtra(id)
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	if body.MigrateCmd != nil {
		mig = strings.TrimSpace(*body.MigrateCmd)
	}
	if body.RateLimitRPM != nil {
		if *body.RateLimitRPM < 0 || *body.RateLimitRPM > 100000 {
			apiErr(w, 400, errors.New("rateLimitRpm must be between 0 and 100000"))
			return
		}
		rpm = *body.RateLimitRPM
	}
	if body.IPAllowlist != nil {
		raw := strings.TrimSpace(*body.IPAllowlist)
		if err := validateIPAllowlist(raw); err != nil {
			apiErr(w, 400, err)
			return
		}
		allow = raw
	}
	if body.PreviewsEnabled != nil {
		prev = *body.PreviewsEnabled
	}
	if err := s.st.SetProjectExtra(id, mig, rpm, allow, prev, pr, exp); err != nil {
		apiErr(w, 500, err)
		return
	}
	_ = s.st.AddEvent("ui", "project.policy", id, fmt.Sprintf("rpm=%d previews=%v", rpm, prev))
	s.handleGetProjectPolicy(w, r)
}

// ---- App PHLEET_DATA_DIR backups ----

func (s *Server) appBackupPath(projectID, backupID string) string {
	return filepath.Join(s.cfg.DataDir, "app-backups", projectID, backupID+".tar.gz.enc")
}

func (s *Server) handleListProjectBackups(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.st.GetProject(id); err != nil {
		apiErr(w, 404, err)
		return
	}
	list, err := s.st.ListAppBackups(id, 50)
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"backups": list})
}

func (s *Server) handleCreateProjectBackup(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	placements, err := s.st.ListProjectPlacements(p.ID)
	if err != nil || len(placements) == 0 {
		apiErr(w, 409, errors.New("project has no placements"))
		return
	}
	target := ""
	for _, pl := range placements {
		if s.hub.Online(pl.ServerID) {
			target = pl.ServerID
			if pl.Status == "running" {
				break
			}
		}
	}
	if target == "" {
		apiErr(w, 409, errors.New("no online replica for this project"))
		return
	}
	b := model.AppBackup{
		ID:        uuid.NewString(),
		ProjectID: p.ID,
		ServerID:  target,
		Status:    "running",
		CreatedAt: time.Now().Unix(),
	}
	if err := s.st.CreateAppBackup(b); err != nil {
		apiErr(w, 500, err)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		_, err := s.hub.Call(ctx, target, agentproto.TypeAppBackup, agentproto.AppBackupRequest{
			ProjectID:  p.ID,
			Slug:       p.Slug,
			BackupID:   b.ID,
			UploadPath: "/api/projects/" + p.ID + "/backups/" + b.ID,
		})
		if err != nil {
			_ = s.st.FinishAppBackup(b.ID, "failed", 0, "", "", err.Error())
		}
	}()
	_ = s.st.AddEvent("ui", "project.backup", p.ID, b.ID)
	writeJSON(w, http.StatusAccepted, map[string]any{"backup": b})
}

func (s *Server) handleProjectBackupUpload(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	b, err := s.st.GetAppBackup(r.PathValue("backupId"))
	if err != nil || b.ProjectID != p.ID {
		apiErr(w, 404, errors.New("backup not found"))
		return
	}
	if s.panelRole(r) != "admin" && !s.projectSourceOnServer(p, r.Header.Get("X-Phleet-Server")) {
		apiErr(w, http.StatusForbidden, errors.New("this phone is not running that project"))
		return
	}
	dest := s.appBackupPath(p.ID, b.ID)
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		apiErr(w, 500, err)
		return
	}
	part := dest + ".part"
	offset := int64(0)
	if v := r.URL.Query().Get("offset"); v != "" {
		n, err := parseNonNegInt64(v)
		if err != nil {
			apiErr(w, 400, err)
			return
		}
		offset = n
	}
	last := true
	if v := r.URL.Query().Get("last"); v != "" {
		last = truthy(v)
	}
	if offset == 0 {
		_ = os.Remove(part)
	}
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	st, err := f.Stat()
	if err != nil || offset != st.Size() {
		f.Close()
		apiErr(w, 409, errors.New("upload offset mismatch"))
		return
	}
	_, _ = f.Seek(offset, io.SeekStart)
	const maxChunk = 48 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxChunk+1)
	n, copyErr := io.Copy(f, io.LimitReader(r.Body, maxChunk+1))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil || n > maxChunk || offset+n > maxBackupBytes {
		_ = os.Remove(part)
		_ = s.st.FinishAppBackup(b.ID, "failed", 0, "", "", "upload rejected")
		apiErr(w, 413, errors.New("upload rejected"))
		return
	}
	if !last {
		writeJSON(w, 200, map[string]any{"ok": true, "received": offset + n})
		return
	}
	info, err := os.Stat(part)
	if err != nil || info.Size() == 0 {
		_ = os.Remove(part)
		_ = s.st.FinishAppBackup(b.ID, "failed", 0, "", "", "empty backup")
		apiErr(w, 400, errors.New("empty backup"))
		return
	}
	encTmp := dest + ".tmp"
	sum, err := secrets.EncryptFile(s.cfg.SessionKey, part, encTmp)
	_ = os.Remove(part)
	if err != nil {
		_ = os.Remove(encTmp)
		_ = s.st.FinishAppBackup(b.ID, "failed", 0, "", "", err.Error())
		apiErr(w, 500, err)
		return
	}
	if err := os.Rename(encTmp, dest); err != nil {
		_ = os.Remove(encTmp)
		apiErr(w, 500, err)
		return
	}
	_ = s.st.FinishAppBackup(b.ID, "complete", info.Size(), sum, dest, "")
	writeJSON(w, 200, map[string]any{"ok": true, "bytes": info.Size()})
}

func (s *Server) handleProjectBackupDownload(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	b, err := s.st.GetAppBackup(r.PathValue("backupId"))
	if err != nil || b.ProjectID != p.ID || b.Status != "complete" {
		apiErr(w, 404, errors.New("backup not found"))
		return
	}
	if s.panelRole(r) != "admin" && !s.projectSourceOnServer(p, r.Header.Get("X-Phleet-Server")) {
		apiErr(w, http.StatusForbidden, errors.New("this phone is not running that project"))
		return
	}
	f, err := os.Open(b.Path)
	if err != nil {
		apiErr(w, 404, errors.New("backup file missing"))
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", "attachment; filename="+p.Slug+"-data-"+b.ID+".tar.gz")
	w.Header().Set("Cache-Control", "no-store")
	if b.Checksum != "" {
		w.Header().Set("X-Checksum-Sha256", b.Checksum)
	}
	if b.Size > 0 {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", b.Size))
	}
	w.WriteHeader(200)
	_ = secrets.DecryptTo(s.cfg.SessionKey, f, w)
}

func (s *Server) handleRestoreProjectBackup(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	var body struct {
		BackupID string `json:"backupId"`
	}
	if err := readJSON(r, &body, 1<<16); err != nil {
		apiErr(w, 400, err)
		return
	}
	b, err := s.st.GetAppBackup(body.BackupID)
	if err != nil || b.ProjectID != p.ID || b.Status != "complete" {
		apiErr(w, 404, errors.New("backup not found"))
		return
	}
	if !s.hub.Online(b.ServerID) {
		apiErr(w, 409, errors.New("target phone is offline"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	if _, err := s.hub.Call(ctx, b.ServerID, agentproto.TypeAppRestore, agentproto.AppRestoreRequest{
		ProjectID:    p.ID,
		Slug:         p.Slug,
		BackupID:     b.ID,
		DownloadPath: "/api/projects/" + p.ID + "/backups/" + b.ID + "/download",
		Checksum:     b.Checksum,
	}); err != nil {
		apiErr(w, 502, err)
		return
	}
	_ = s.st.AddEvent("ui", "project.backup_restore", p.ID, b.ID)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func parseNonNegInt64(raw string) (int64, error) {
	var n int64
	_, err := fmt.Sscanf(strings.TrimSpace(raw), "%d", &n)
	if err != nil || n < 0 {
		return 0, errors.New("invalid offset")
	}
	return n, nil
}

// ---- Branch / PR Preview environments ----

func (s *Server) handleListPreviews(w http.ResponseWriter, r *http.Request) {
	parent, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	all, err := s.st.ListProjects()
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	out := []projectView{}
	for _, p := range all {
		if p.ParentID == parent.ID && p.Kind != "stack" {
			_, _, _, _, pr, exp, _ := s.st.GetProjectExtra(p.ID)
			if pr > 0 || exp > 0 {
				v := s.buildProjectView(p, false)
				v.PreviewPR = pr
				v.ExpiresAt = exp
				out = append(out, v)
			}
		}
	}
	writeJSON(w, 200, map[string]any{"previews": out})
}

func (s *Server) handleCreatePreview(w http.ResponseWriter, r *http.Request) {
	parent, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	var body struct {
		PRNumber int    `json:"prNumber"`
		Branch   string `json:"branch"`
		Ref      string `json:"ref"`
		TTLHours int    `json:"ttlHours"`
	}
	if err := readJSON(r, &body, 64<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	if body.PRNumber <= 0 {
		apiErr(w, 400, errors.New("prNumber must be positive"))
		return
	}
	ttl := body.TTLHours
	if ttl <= 0 {
		ttl = 72
	}
	pv, err := s.upsertPreview(parent, body.PRNumber, strings.TrimSpace(body.Branch), strings.TrimSpace(body.Ref), time.Duration(ttl)*time.Hour)
	if err != nil {
		apiErr(w, 409, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"preview": pv})
}

func (s *Server) upsertPreview(parent model.Project, prNum int, branch, ref string, ttl time.Duration) (projectView, error) {
	if parent.SourceType != "git" || strings.TrimSpace(parent.Repo) == "" {
		return projectView{}, errors.New("preview environments require a git project")
	}
	slug := fmt.Sprintf("pr-%d-%s", prNum, parent.Slug)
	if len(slug) > 48 {
		slug = strings.TrimRight(slug[:48], "-")
	}
	expires := time.Now().Add(ttl).Unix()
	var child model.Project
	existing, err := s.st.GetProjectBySlug(slug)
	if err == nil {
		child = existing
		if branch != "" {
			child.Branch = branch
		}
		_ = s.st.UpdateProject(child)
	} else {
		if branch == "" {
			branch = parent.Branch
		}
		previewHost := slug + "." + s.appSuffix()
		if s.OwnerPrefix() {
			if h, herr := s.uniqueResourceHost(fmt.Sprintf("pr%d-", prNum), parent.Owner, parent.Slug, true); herr == nil {
				previewHost = h
			}
		}
		child = model.Project{
			ID:              uuid.NewString(),
			Name:            fmt.Sprintf("%s PR #%d", parent.Name, prNum),
			Slug:            slug,
			Repo:            parent.Repo,
			Branch:          branch,
			GitAuthType:     parent.GitAuthType,
			GitAuthUsername: parent.GitAuthUsername,
			GitAuthEnc:      parent.GitAuthEnc,
			Runtime:         parent.Runtime,
			BuildCmd:        parent.BuildCmd,
			StartCmd:        parent.StartCmd,
			StaticDir:       parent.StaticDir,
			HealthPath:      parent.HealthPath,
			Hostname:        previewHost,
			Owner:           parent.Owner,
			Replicas:        1,
			PinnedServer:    parent.PinnedServer,
			Selector:        parent.Selector,
			SourceType:      "git",
			ParentID:        parent.ID,
			Kind:            normalizeProjectKind(parent.Kind),
			EnvEnc:          parent.EnvEnc,
			CreatedAt:       time.Now().Unix(),
		}
		if err := s.st.CreateProject(child); err != nil {
			return projectView{}, err
		}
	}
	mig, _, _, _, _, _, _ := s.st.GetProjectExtra(parent.ID)
	_ = s.st.SetProjectExtra(child.ID, mig, 0, "", false, prNum, expires)
	child.MigrateCmd = mig
	child.PreviewPR = prNum
	child.ExpiresAt = expires

	if pls, err := s.ensurePlacements(child); err == nil {
		for _, pl := range pls {
			if s.hub.Online(pl.ServerID) {
				_, _ = s.startDeployment(child, pl, ref)
			} else {
				_, _ = s.queueDeployment(child, pl, ref)
			}
		}
	}
	_ = s.st.AddEvent("webhook", "preview.upsert", child.ID, fmt.Sprintf("PR #%d (%s)", prNum, child.Hostname))
	return s.buildProjectView(child, false), nil
}

func (s *Server) deletePreviewByPR(parent model.Project, prNum int) bool {
	slug := fmt.Sprintf("pr-%d-%s", prNum, parent.Slug)
	if len(slug) > 48 {
		slug = strings.TrimRight(slug[:48], "-")
	}
	child, err := s.st.GetProjectBySlug(slug)
	if err != nil {
		return false
	}
	s.destroyPreviewProject(child)
	return true
}

func (s *Server) handleDeletePreview(w http.ResponseWriter, r *http.Request) {
	parent, err := s.st.GetProject(r.PathValue("id"))
	if err != nil {
		apiErr(w, 404, err)
		return
	}
	var prNum int
	if _, err := fmt.Sscanf(r.PathValue("pr"), "%d", &prNum); err != nil || prNum <= 0 {
		apiErr(w, 400, errors.New("invalid preview PR number"))
		return
	}
	if !s.deletePreviewByPR(parent, prNum) {
		apiErr(w, 404, errors.New("preview not found"))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) destroyPreviewProject(p model.Project) {
	placements, _ := s.st.ListProjectPlacements(p.ID)
	for _, pl := range placements {
		if !s.hub.Online(pl.ServerID) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		_, _ = s.hub.Call(ctx, pl.ServerID, agentproto.TypeAppControl, agentproto.AppControlRequest{Slug: p.Slug, Action: "delete", PurgeData: true})
		cancel()
	}
	_ = s.st.DeleteProject(p.ID)
	_ = s.st.AddEvent("scheduler", "preview.deleted", p.ID, p.Slug)
}

func (s *Server) pruneExpiredPreviews() {
	ids, err := s.st.ListExpiredPreviews(time.Now().Unix())
	if err != nil {
		return
	}
	for _, id := range ids {
		p, err := s.st.GetProject(id)
		if err != nil {
			continue
		}
		s.destroyPreviewProject(p)
	}
}
