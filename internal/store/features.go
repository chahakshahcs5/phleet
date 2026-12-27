package store

import (
	"database/sql"
	"errors"

	"phleet/internal/model"
)

// ---- Project extra settings (migrate, rate limit, IP allowlist, previews) ----

func (s *Store) GetProjectExtra(id string) (migrateCmd string, rateLimitRPM int, ipAllowlist string, previewsEnabled bool, previewPR int, expiresAt int64, err error) {
	var prev int
	err = s.db.QueryRow(`SELECT migrate_cmd,rate_limit_rpm,ip_allowlist,previews_enabled,preview_pr,expires_at FROM projects WHERE id=?`, id).
		Scan(&migrateCmd, &rateLimitRPM, &ipAllowlist, &prev, &previewPR, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, "", false, 0, 0, ErrNotFound
	}
	return migrateCmd, rateLimitRPM, ipAllowlist, prev != 0, previewPR, expiresAt, err
}

func (s *Store) SetProjectExtra(id, migrateCmd string, rateLimitRPM int, ipAllowlist string, previewsEnabled bool, previewPR int, expiresAt int64) error {
	prev := 0
	if previewsEnabled {
		prev = 1
	}
	_, err := s.db.Exec(`UPDATE projects SET migrate_cmd=?, rate_limit_rpm=?, ip_allowlist=?, previews_enabled=?, preview_pr=?, expires_at=? WHERE id=?`,
		migrateCmd, rateLimitRPM, ipAllowlist, prev, previewPR, expiresAt, id)
	return err
}

func (s *Store) ListExpiredPreviews(cutoff int64) ([]string, error) {
	rows, err := s.db.Query(`SELECT id FROM projects WHERE expires_at > 0 AND expires_at <= ?`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ---- Addon quota mode & S3 mirror ----

func (s *Store) GetAddonQuotaMode(id string) (string, error) {
	var mode string
	err := s.db.QueryRow(`SELECT quota_mode FROM addons WHERE id=?`, id).Scan(&mode)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if mode == "" {
		mode = "advisory"
	}
	return mode, err
}

func (s *Store) SetAddonQuotaMode(id, mode string) error {
	if mode != "readonly" {
		mode = "advisory"
	}
	_, err := s.db.Exec(`UPDATE addons SET quota_mode=?, updated_at=? WHERE id=?`, mode, now(), id)
	return err
}

func (s *Store) GetAddonMirror(id string) (serverID, status string, at int64, err error) {
	err = s.db.QueryRow(`SELECT mirror_server_id,mirror_status,mirror_at FROM addons WHERE id=?`, id).
		Scan(&serverID, &status, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", 0, ErrNotFound
	}
	return serverID, status, at, err
}

func (s *Store) SetAddonMirror(id, serverID, status string, at int64) error {
	_, err := s.db.Exec(`UPDATE addons SET mirror_server_id=?, mirror_status=?, mirror_at=?, updated_at=? WHERE id=?`,
		serverID, status, at, now(), id)
	return err
}

// ---- App PHLEET_DATA_DIR backups ----

func (s *Store) CreateAppBackup(b model.AppBackup) error {
	ts := now()
	if b.CreatedAt == 0 {
		b.CreatedAt = ts
	}
	_, err := s.db.Exec(`INSERT INTO app_backups (id,project_id,server_id,status,size,checksum,path,error,created_at,finished_at)
VALUES (?,?,?,?,?,?,?,?,?,?)`,
		b.ID, b.ProjectID, b.ServerID, b.Status, b.Size, b.Checksum, b.Path, b.Error, b.CreatedAt, b.FinishedAt)
	return err
}

func (s *Store) FinishAppBackup(id, status string, size int64, checksum, path, errMsg string) error {
	_, err := s.db.Exec(`UPDATE app_backups SET status=?, size=?, checksum=?, path=?, error=?, finished_at=? WHERE id=?`,
		status, size, checksum, path, errMsg, now(), id)
	return err
}

func (s *Store) GetAppBackup(id string) (model.AppBackup, error) {
	var b model.AppBackup
	err := s.db.QueryRow(`SELECT id,project_id,server_id,status,size,checksum,path,error,created_at,finished_at FROM app_backups WHERE id=?`, id).
		Scan(&b.ID, &b.ProjectID, &b.ServerID, &b.Status, &b.Size, &b.Checksum, &b.Path, &b.Error, &b.CreatedAt, &b.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound
	}
	return b, err
}

func (s *Store) ListAppBackups(projectID string, limit int) ([]model.AppBackup, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.db.Query(`SELECT id,project_id,server_id,status,size,checksum,path,error,created_at,finished_at FROM app_backups WHERE project_id=? ORDER BY created_at DESC LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.AppBackup{}
	for rows.Next() {
		var b model.AppBackup
		if err := rows.Scan(&b.ID, &b.ProjectID, &b.ServerID, &b.Status, &b.Size, &b.Checksum, &b.Path, &b.Error, &b.CreatedAt, &b.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ---- Saved addon queries ----

func (s *Store) CreateSavedQuery(q model.SavedQuery) error {
	if q.CreatedAt == 0 {
		q.CreatedAt = now()
	}
	_, err := s.db.Exec(`INSERT INTO saved_queries (id,addon_id,name,query,created_at) VALUES (?,?,?,?,?)`,
		q.ID, q.AddonID, q.Name, q.Query, q.CreatedAt)
	return err
}

func (s *Store) ListSavedQueries(addonID string) ([]model.SavedQuery, error) {
	rows, err := s.db.Query(`SELECT id,addon_id,name,query,created_at FROM saved_queries WHERE addon_id=? ORDER BY created_at DESC`, addonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SavedQuery{}
	for rows.Next() {
		var q model.SavedQuery
		if err := rows.Scan(&q.ID, &q.AddonID, &q.Name, &q.Query, &q.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *Store) DeleteSavedQuery(addonID, id string) error {
	_, err := s.db.Exec(`DELETE FROM saved_queries WHERE addon_id=? AND id=?`, addonID, id)
	return err
}

// ---- Server-side sessions ----

func (s *Store) CreateSession(sess model.Session) error {
	if sess.CreatedAt == 0 {
		sess.CreatedAt = now()
	}
	_, err := s.db.Exec(`INSERT INTO sessions (id,user_id,username,role,ip,user_agent,created_at,expires_at,revoked_at) VALUES (?,?,?,?,?,?,?,?,0)`,
		sess.ID, sess.UserID, sess.Username, sess.Role, sess.IP, sess.UserAgent, sess.CreatedAt, sess.ExpiresAt)
	return err
}

func (s *Store) IsSessionActive(id string) bool {
	if id == "" {
		return false
	}
	var expires, revoked int64
	err := s.db.QueryRow(`SELECT expires_at,revoked_at FROM sessions WHERE id=?`, id).Scan(&expires, &revoked)
	if err != nil {
		return false
	}
	return revoked == 0 && expires > now()
}

func (s *Store) RevokeSession(id string) error {
	_, err := s.db.Exec(`UPDATE sessions SET revoked_at=? WHERE id=? AND revoked_at=0`, now(), id)
	return err
}

func (s *Store) RevokeAllSessions() error {
	_, err := s.db.Exec(`UPDATE sessions SET revoked_at=? WHERE revoked_at=0`, now())
	return err
}

func (s *Store) ListSessions() ([]model.Session, error) {
	rows, err := s.db.Query(`SELECT id,user_id,username,role,ip,user_agent,created_at,expires_at,revoked_at FROM sessions WHERE revoked_at=0 AND expires_at > ? ORDER BY created_at DESC LIMIT 200`, now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Session{}
	for rows.Next() {
		var x model.Session
		if err := rows.Scan(&x.ID, &x.UserID, &x.Username, &x.Role, &x.IP, &x.UserAgent, &x.CreatedAt, &x.ExpiresAt, &x.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) PruneSessions(cutoff int64) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE expires_at < ? OR (revoked_at > 0 AND revoked_at < ?)`, cutoff, cutoff)
	return err
}

// ---- Per-project RBAC scopes ----

func (s *Store) SetUserProjectScopes(userID string, projectIDs []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM user_project_scopes WHERE user_id=?`, userID); err != nil {
		return err
	}
	for _, pid := range projectIDs {
		if pid == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO user_project_scopes (user_id,project_id) VALUES (?,?)`, userID, pid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListUserProjectScopes(userID string) ([]string, error) {
	rows, err := s.db.Query(`SELECT project_id FROM user_project_scopes WHERE user_id=? ORDER BY project_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var pid string
		if err := rows.Scan(&pid); err != nil {
			return nil, err
		}
		out = append(out, pid)
	}
	return out, rows.Err()
}

// ---- Web Push subscriptions ----

func (s *Store) UpsertPushSubscription(sub model.PushSubscription) error {
	if sub.CreatedAt == 0 {
		sub.CreatedAt = now()
	}
	_, err := s.db.Exec(`INSERT INTO push_subscriptions (id,endpoint,p256dh,auth,created_at)
VALUES (?,?,?,?,?)
ON CONFLICT(endpoint) DO UPDATE SET p256dh=excluded.p256dh, auth=excluded.auth`,
		sub.ID, sub.Endpoint, sub.P256DH, sub.Auth, sub.CreatedAt)
	return err
}

func (s *Store) ListPushSubscriptions() ([]model.PushSubscription, error) {
	rows, err := s.db.Query(`SELECT id,endpoint,p256dh,auth,created_at FROM push_subscriptions ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PushSubscription{}
	for rows.Next() {
		var sub model.PushSubscription
		if err := rows.Scan(&sub.ID, &sub.Endpoint, &sub.P256DH, &sub.Auth, &sub.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

func (s *Store) DeletePushSubscription(endpoint string) error {
	_, err := s.db.Exec(`DELETE FROM push_subscriptions WHERE endpoint=?`, endpoint)
	return err
}
