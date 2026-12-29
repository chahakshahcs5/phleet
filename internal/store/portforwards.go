package store

import (
	"database/sql"
	"errors"

	"phleet/internal/model"
)

const portForwardCols = `id,project_id,name,protocol,public_port,target_port,enabled,ip_allowlist,created_at`

func (s *Store) scanPortForward(row interface{ Scan(...any) error }) (model.PortForward, error) {
	var pf model.PortForward
	var enabled int
	err := row.Scan(&pf.ID, &pf.ProjectID, &pf.Name, &pf.Protocol, &pf.PublicPort,
		&pf.TargetPort, &enabled, &pf.IPAllowlist, &pf.CreatedAt)
	pf.Enabled = enabled != 0
	if errors.Is(err, sql.ErrNoRows) {
		return pf, ErrNotFound
	}
	return pf, err
}

func (s *Store) CreatePortForward(pf model.PortForward) error {
	if pf.CreatedAt == 0 {
		pf.CreatedAt = now()
	}
	if pf.Protocol == "" {
		pf.Protocol = "tcp"
	}
	enabled := 0
	if pf.Enabled {
		enabled = 1
	}
	_, err := s.db.Exec(`INSERT INTO port_forwards (id,project_id,name,protocol,public_port,target_port,enabled,ip_allowlist,created_at)
VALUES (?,?,?,?,?,?,?,?,?)`,
		pf.ID, pf.ProjectID, pf.Name, pf.Protocol, pf.PublicPort, pf.TargetPort, enabled, pf.IPAllowlist, pf.CreatedAt)
	return err
}

func (s *Store) UpdatePortForward(pf model.PortForward) error {
	enabled := 0
	if pf.Enabled {
		enabled = 1
	}
	_, err := s.db.Exec(`UPDATE port_forwards SET name=?, target_port=?, enabled=?, ip_allowlist=? WHERE id=?`,
		pf.Name, pf.TargetPort, enabled, pf.IPAllowlist, pf.ID)
	return err
}

func (s *Store) GetPortForward(id string) (model.PortForward, error) {
	return s.scanPortForward(s.db.QueryRow(`SELECT `+portForwardCols+` FROM port_forwards WHERE id=?`, id))
}

func (s *Store) ListPortForwards(projectID string) ([]model.PortForward, error) {
	rows, err := s.db.Query(`SELECT `+portForwardCols+` FROM port_forwards WHERE project_id=? ORDER BY public_port`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PortForward{}
	for rows.Next() {
		pf, err := s.scanPortForward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pf)
	}
	return out, rows.Err()
}

func (s *Store) ListAllPortForwards() ([]model.PortForward, error) {
	rows, err := s.db.Query(`SELECT ` + portForwardCols + ` FROM port_forwards ORDER BY public_port`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PortForward{}
	for rows.Next() {
		pf, err := s.scanPortForward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pf)
	}
	return out, rows.Err()
}

func (s *Store) DeletePortForward(id string) error {
	_, err := s.db.Exec(`DELETE FROM port_forwards WHERE id=?`, id)
	return err
}

func (s *Store) DeleteProjectPortForwards(projectID string) error {
	_, err := s.db.Exec(`DELETE FROM port_forwards WHERE project_id=?`, projectID)
	return err
}

func (s *Store) UsedPublicPorts(protocol string) (map[int]bool, error) {
	rows, err := s.db.Query(`SELECT public_port FROM port_forwards WHERE protocol=? AND public_port>0`, protocol)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]bool{}
	for rows.Next() {
		var p int
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}
