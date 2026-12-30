package store

import (
	"database/sql"
	"errors"

	"phleet/internal/model"
)

const addonExposureCols = `id,addon_id,name,kind,protocol,target_port,public_port,bind_ip,bridge_port,domain,alpn,tls_mode,ip_allowlist,enabled,created_at,updated_at`

func (s *Store) scanAddonExposure(row interface{ Scan(...any) error }) (model.AddonExposure, error) {
	var e model.AddonExposure
	var enabled int
	err := row.Scan(&e.ID, &e.AddonID, &e.Name, &e.Kind, &e.Protocol, &e.TargetPort, &e.PublicPort,
		&e.BindIP, &e.BridgePort, &e.Domain, &e.ALPN, &e.TLSMode, &e.IPAllowlist, &enabled, &e.CreatedAt, &e.UpdatedAt)
	e.Enabled = enabled != 0
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

func (s *Store) CreateAddonExposure(e model.AddonExposure) error {
	if e.CreatedAt == 0 {
		e.CreatedAt = now()
	}
	if e.UpdatedAt == 0 {
		e.UpdatedAt = e.CreatedAt
	}
	enabled := 0
	if e.Enabled {
		enabled = 1
	}
	_, err := s.db.Exec(`INSERT INTO addon_exposures
(id,addon_id,name,kind,protocol,target_port,public_port,bind_ip,bridge_port,domain,alpn,tls_mode,ip_allowlist,enabled,created_at,updated_at)
VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		e.ID, e.AddonID, e.Name, e.Kind, e.Protocol, e.TargetPort, e.PublicPort, e.BindIP, e.BridgePort,
		e.Domain, e.ALPN, e.TLSMode, e.IPAllowlist, enabled, e.CreatedAt, e.UpdatedAt)
	return err
}

func (s *Store) UpdateAddonExposure(e model.AddonExposure) error {
	enabled := 0
	if e.Enabled {
		enabled = 1
	}
	_, err := s.db.Exec(`UPDATE addon_exposures SET name=?, protocol=?, target_port=?, public_port=?, bind_ip=?,
bridge_port=?, domain=?, alpn=?, tls_mode=?, ip_allowlist=?, enabled=?, updated_at=? WHERE id=?`,
		e.Name, e.Protocol, e.TargetPort, e.PublicPort, e.BindIP, e.BridgePort, e.Domain, e.ALPN, e.TLSMode,
		e.IPAllowlist, enabled, now(), e.ID)
	return err
}

func (s *Store) DeleteAddonExposure(id string) error {
	_, err := s.db.Exec(`DELETE FROM addon_exposures WHERE id=?`, id)
	return err
}

func (s *Store) GetAddonExposure(id string) (model.AddonExposure, error) {
	return s.scanAddonExposure(s.db.QueryRow(`SELECT `+addonExposureCols+` FROM addon_exposures WHERE id=?`, id))
}

func (s *Store) ListAddonExposures(addonID string) ([]model.AddonExposure, error) {
	rows, err := s.db.Query(`SELECT `+addonExposureCols+` FROM addon_exposures WHERE addon_id=? ORDER BY created_at, id`, addonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.AddonExposure{}
	for rows.Next() {
		e, err := s.scanAddonExposure(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ListAllAddonExposures() ([]model.AddonExposure, error) {
	rows, err := s.db.Query(`SELECT ` + addonExposureCols + ` FROM addon_exposures ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.AddonExposure{}
	for rows.Next() {
		e, err := s.scanAddonExposure(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) DeleteAddonExposuresForAddon(addonID string) error {
	_, err := s.db.Exec(`DELETE FROM addon_exposures WHERE addon_id=?`, addonID)
	return err
}
