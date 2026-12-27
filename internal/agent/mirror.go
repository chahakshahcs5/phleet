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

// handleAddonMirror exports or imports an S3/object-storage bucket directory
// as a tar.gz snapshot through the authenticated control-plane transfer path.
func (a *Agent) handleAddonMirror(ctx context.Context, req agentproto.AddonMirrorRequest) error {
	if !slugRe.MatchString(req.Slug) {
		return errors.New("invalid slug")
	}
	if !taskIDRe.MatchString(req.BackupID) {
		return errors.New("invalid backup id")
	}
	tmpDir := filepath.Join(a.cfg.StateDir, "tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return err
	}
	archive := filepath.Join(tmpDir, "mirror-"+req.BackupID+".tar.gz")
	defer os.Remove(archive)

	mctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	switch req.Mode {
	case "export":
		dir, err := a.addonDir(req.DataDir)
		if err != nil {
			return err
		}
		if err := a.runCommand(mctx, dir, "tar", []string{"-czf", archive, "."}, os.Environ(), func(string) {}); err != nil {
			return fmt.Errorf("mirror export: %w", err)
		}
		return a.uploadFile(mctx, req.TransferPath, archive)
	case "import":
		targetDir := req.TargetDir
		if targetDir == "" {
			targetDir = filepath.Join(a.addonRoot(), req.Slug+"-mirror")
		}
		dir, err := a.addonDir(targetDir)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if err := a.downloadFile(mctx, req.TransferPath, archive); err != nil {
			return fmt.Errorf("mirror download: %w", err)
		}
		if req.Checksum != "" {
			sum, err := fileSHA256(archive)
			if err != nil || !strings.EqualFold(sum, req.Checksum) {
				return errors.New("mirror checksum mismatch")
			}
		}
		return a.runCommand(mctx, dir, "tar", []string{"-xzf", archive, "-C", dir}, os.Environ(), func(string) {})
	default:
		return fmt.Errorf("unknown mirror mode %q", req.Mode)
	}
}
