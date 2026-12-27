//go:build linux

package agent

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRotateLogCopyTruncate(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "agent.log")
	small := bytes.Repeat([]byte("a"), 128)
	if err := os.WriteFile(p, small, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rotateLogCopyTruncate(p, 1024); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p + ".old"); !os.IsNotExist(err) {
		t.Fatalf("small log should not rotate")
	}

	large := append(bytes.Repeat([]byte("x"), 1024), bytes.Repeat([]byte("y"), 512)...)
	if err := os.WriteFile(p, large, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rotateLogCopyTruncate(p, 1024); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil || info.Size() != 0 {
		t.Fatalf("expected truncated file, got size=%v err=%v", info.Size(), err)
	}
	old, err := os.ReadFile(p + ".old")
	if err != nil || len(old) != 1024 || !bytes.HasSuffix(old, bytes.Repeat([]byte("y"), 512)) {
		t.Fatalf("unexpected rotated tail: len=%d err=%v", len(old), err)
	}
}

func TestUpdatePubPinned(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "update.pub")
	if updatePubPinned(p) {
		t.Fatalf("missing file should not be pinned")
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if updatePubPinned(p) {
		t.Fatalf("empty file should not be pinned")
	}
	if err := os.WriteFile(p, []byte("abc=\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !updatePubPinned(p) {
		t.Fatalf("non-empty file should be pinned")
	}
}
