//go:build linux

package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"phleet/internal/agentproto"
)

func (a *Agent) handleAppBackup(ctx context.Context, req agentproto.AppBackupRequest) error {
	if !slugRe.MatchString(req.Slug) {
		return errors.New("invalid slug")
	}
	if !taskIDRe.MatchString(req.BackupID) {
		return errors.New("invalid backup id")
	}
	dataDir := filepath.Join(a.appBase(req.Slug), "shared", "data")
	if st, err := os.Stat(dataDir); err != nil || !st.IsDir() {
		return fmt.Errorf("app data directory does not exist: %s", dataDir)
	}
	tmpDir := filepath.Join(a.cfg.StateDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return err
	}
	dest := filepath.Join(tmpDir, "appbk-"+req.BackupID+".tar.gz")
	defer os.Remove(dest)

	bctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	if err := a.runCommand(bctx, dataDir, "tar", []string{"-czf", dest, "."}, os.Environ(), func(string) {}); err != nil {
		return fmt.Errorf("archive data dir: %w", err)
	}
	return a.uploadFile(bctx, req.UploadPath, dest)
}

func (a *Agent) handleAppRestore(ctx context.Context, req agentproto.AppRestoreRequest) error {
	if !slugRe.MatchString(req.Slug) {
		return errors.New("invalid slug")
	}
	if !taskIDRe.MatchString(req.BackupID) {
		return errors.New("invalid backup id")
	}
	dataDir := filepath.Join(a.appBase(req.Slug), "shared", "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	tmpDir := filepath.Join(a.cfg.StateDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return err
	}
	src := filepath.Join(tmpDir, "apprestore-"+req.BackupID+".tar.gz")
	defer os.Remove(src)

	rctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	if err := a.downloadFile(rctx, req.DownloadPath, src); err != nil {
		return fmt.Errorf("download backup: %w", err)
	}
	if req.Checksum != "" {
		sum, err := fileSHA256(src)
		if err != nil || !strings.EqualFold(sum, req.Checksum) {
			return errors.New("backup checksum mismatch; refusing to restore")
		}
	}
	return a.runCommand(rctx, dataDir, "tar", []string{"-xzf", src, "-C", dataDir}, os.Environ(), func(string) {})
}
