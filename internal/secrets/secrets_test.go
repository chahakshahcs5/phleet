package secrets

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	key := []byte("test-key-0123456789")
	plain := []byte(`{"DATABASE_URL":"postgres://x","TOKEN":"s3cret"}`)
	enc, err := Encrypt(key, plain)
	if err != nil {
		t.Fatal(err)
	}
	if enc == string(plain) {
		t.Fatal("plaintext leaked")
	}
	dec, err := Decrypt(key, enc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dec, plain) {
		t.Fatalf("roundtrip mismatch: %q", dec)
	}
	if _, err := Decrypt([]byte("other-key"), enc); err == nil {
		t.Fatal("expected failure with the wrong key")
	}
	if empty, err := Decrypt(key, ""); err != nil || len(empty) != 0 {
		t.Fatalf("empty ciphertext should decrypt to empty: %v %q", err, empty)
	}
}

func TestEncryptedFileRoundTrip(t *testing.T) {
	key := []byte("test-key-0123456789")
	dir := t.TempDir()
	src := filepath.Join(dir, "dump.bin")
	plain := bytes.Repeat([]byte("phone backup data\n"), 200000)
	if err := os.WriteFile(src, plain, 0o600); err != nil {
		t.Fatal(err)
	}
	enc := filepath.Join(dir, "dump.enc")
	sum, err := EncryptFile(key, src, enc)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(enc)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("phone backup data")) {
		t.Fatal("plaintext leaked into encrypted backup")
	}
	f, err := os.Open(enc)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out bytes.Buffer
	if err := DecryptTo(key, f, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), plain) {
		t.Fatalf("roundtrip mismatch: %d bytes", out.Len())
	}
	if sum == "" {
		t.Fatal("missing plaintext checksum")
	}

	// Trailing garbage after the terminator must be rejected.
	withTrailing := append(append([]byte{}, raw...), byte(0x42))
	var out2 bytes.Buffer
	if err := DecryptTo(key, bytes.NewReader(withTrailing), &out2); err == nil {
		t.Fatal("expected error for trailing data after backup end marker")
	}

	// Truncating before the authenticated end marker must be rejected.
	if len(raw) > 20 {
		// Replace the final chunk + 0 terminator with just a 0 terminator.
		if idx := bytes.Index(raw, []byte{0, 0, 0, 0}); idx > 0 {
			truncated := append(append([]byte{}, raw[:len(fileMagicV2)]...), 0, 0, 0, 0)
			var out3 bytes.Buffer
			if err := DecryptTo(key, bytes.NewReader(truncated), &out3); err == nil {
				t.Fatal("expected error for missing authenticated end marker")
			}
		}
	}
}
