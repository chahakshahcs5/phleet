//go:build linux

package agent

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const agentLogMaxBytes = 5 << 20 // 5 MB per agent log before copy-truncate rotation.

// logRotateLoop periodically caps agent.log and runsvdir.log so runaway
// reconnect or supervisor output cannot exhaust phone flash storage.
func (a *Agent) logRotateLoop(ctx context.Context) {
	a.rotateAgentLogs()
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.rotateAgentLogs()
		}
	}
}

func (a *Agent) rotateAgentLogs() {
	if a.cfg.StateDir == "" {
		return
	}
	for _, name := range []string{"agent.log", "runsvdir.log"} {
		if err := rotateLogCopyTruncate(filepath.Join(a.cfg.StateDir, name), agentLogMaxBytes); err != nil {
			a.log.Debug("rotate log skipped", "file", name, "err", err)
		}
	}
}

// rotateLogCopyTruncate copies the tail (up to maxBytes) to path+".old" and
// truncates path in place, which stays safe while runsv/runsvdir hold the fd.
func rotateLogCopyTruncate(path string, maxBytes int64) error {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() <= maxBytes {
		return nil
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()

	start := info.Size() - maxBytes
	if start < 0 {
		start = 0
	}
	if _, err := src.Seek(start, io.SeekStart); err != nil {
		return err
	}
	tmp := path + ".old.tmp"
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, io.LimitReader(src, maxBytes)); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path+".old"); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Truncate(path, 0)
}

func updatePubPinned(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}

func countRunsvdirProcesses() int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	count := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if len(name) == 0 || name[0] < '0' || name[0] > '9' {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", name, "comm"))
		if err != nil {
			continue
		}
		if strings.TrimSpace(string(b)) == "runsvdir" {
			count++
		}
	}
	return count
}
