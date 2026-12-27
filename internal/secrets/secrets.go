// Package secrets encrypts project environment variables at rest with
// AES-256-GCM. The key is derived from the control plane session secret.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

func deriveWithContext(key []byte, label string) []byte {
	buf := make([]byte, 0, len(label)+len(key))
	buf = append(buf, label...)
	buf = append(buf, key...)
	sum := sha256.Sum256(buf)
	return sum[:]
}

func derive(key []byte) []byte {
	return deriveWithContext(key, "phleet-env-v1|")
}

func deriveBackupKey(key []byte) []byte {
	return deriveWithContext(key, "phleet-backup-v2|")
}

func Encrypt(key, plaintext []byte) (string, error) {
	block, err := aes.NewCipher(derive(key))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, plaintext, nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

func Decrypt(key []byte, encoded string) ([]byte, error) {
	if encoded == "" {
		return []byte{}, nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(derive(key))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, fmt.Errorf("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ct, nil)
}

const (
	fileMagicV1 = "PHLEETBK1"
	fileMagicV2 = "PHLEETBK2"
	fileChunk   = 1 << 20
)

func fileGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(derive(key))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func fileGCMV2(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(deriveBackupKey(key))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func chunkAAD(index uint64, final byte) []byte {
	var aad [9]byte
	binary.BigEndian.PutUint64(aad[:8], index)
	aad[8] = final
	return aad[:]
}

// EncryptFile encrypts src into dst with chunked AES-256-GCM (PHLEETBK2) and
// returns the SHA-256 of the plaintext. Each chunk authenticates its sequence
// index and finality flag via AAD, preventing reordering, duplication,
// truncation, or splicing.
//
//	"PHLEETBK2" | repeated (4-byte length, 12-byte nonce, ciphertext+tag) | 0
func EncryptFile(key []byte, srcPath, dstPath string) (string, error) {
	in, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	ok := false
	defer func() {
		_ = out.Close()
		if !ok {
			_ = os.Remove(dstPath)
		}
	}()
	gcm, err := fileGCMV2(key)
	if err != nil {
		return "", err
	}
	if _, err := out.Write([]byte(fileMagicV2)); err != nil {
		return "", err
	}
	h := sha256.New()
	buf := make([]byte, fileChunk)
	var lenBuf [4]byte
	var index uint64
	for {
		n, readErr := io.ReadFull(in, buf)
		if n > 0 {
			if _, err := h.Write(buf[:n]); err != nil {
				return "", err
			}
			nonce := make([]byte, gcm.NonceSize())
			if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
				return "", err
			}
			sealed := gcm.Seal(nil, nonce, buf[:n], chunkAAD(index, 0))
			binary.BigEndian.PutUint32(lenBuf[:], uint32(len(nonce)+len(sealed)))
			if _, err := out.Write(lenBuf[:]); err != nil {
				return "", err
			}
			if _, err := out.Write(nonce); err != nil {
				return "", err
			}
			if _, err := out.Write(sealed); err != nil {
				return "", err
			}
			index++
		}
		if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
			break
		}
		if readErr != nil {
			return "", readErr
		}
	}
	// Authenticate end-of-stream with an empty final chunk binding total count.
	finalNonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, finalNonce); err != nil {
		return "", err
	}
	finalSealed := gcm.Seal(nil, finalNonce, nil, chunkAAD(index, 1))
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(finalNonce)+len(finalSealed)))
	if _, err := out.Write(lenBuf[:]); err != nil {
		return "", err
	}
	if _, err := out.Write(finalNonce); err != nil {
		return "", err
	}
	if _, err := out.Write(finalSealed); err != nil {
		return "", err
	}
	binary.BigEndian.PutUint32(lenBuf[:], 0)
	if _, err := out.Write(lenBuf[:]); err != nil {
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	ok = true
	return hex.EncodeToString(h.Sum(nil)), nil
}

// DecryptTo streams a file written by EncryptFile (PHLEETBK2 or legacy
// PHLEETBK1) to w.
func DecryptTo(key []byte, r io.Reader, w io.Writer) error {
	magic := make([]byte, len(fileMagicV1))
	if _, err := io.ReadFull(r, magic); err != nil {
		return fmt.Errorf("backup header: %w", err)
	}
	var gcm cipher.AEAD
	var err error
	v2 := false
	switch string(magic) {
	case fileMagicV2:
		v2 = true
		gcm, err = fileGCMV2(key)
	case fileMagicV1:
		gcm, err = fileGCM(key)
	default:
		return fmt.Errorf("backup is not in the encrypted format")
	}
	if err != nil {
		return err
	}
	var lenBuf [4]byte
	var index uint64
	sawFinal := false
	for {
		if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
			return fmt.Errorf("backup chunk header: %w", err)
		}
		n := binary.BigEndian.Uint32(lenBuf[:])
		if n == 0 {
			if v2 && !sawFinal {
				return fmt.Errorf("backup truncated before authenticated end marker")
			}
			var extra [1]byte
			if m, _ := r.Read(extra[:]); m > 0 {
				return fmt.Errorf("unexpected trailing data after backup end marker")
			}
			return nil
		}
		if sawFinal {
			return fmt.Errorf("unexpected chunk after authenticated end marker")
		}
		maxChunk := uint32(fileChunk + gcm.Overhead() + gcm.NonceSize())
		if n > maxChunk {
			return fmt.Errorf("backup chunk is too large")
		}
		payload := make([]byte, n)
		if _, err := io.ReadFull(r, payload); err != nil {
			return fmt.Errorf("backup chunk: %w", err)
		}
		nonce := payload[:gcm.NonceSize()]
		var plain []byte
		if v2 {
			isFinal := len(payload)-gcm.NonceSize()-gcm.Overhead() == 0
			finalFlag := byte(0)
			if isFinal {
				finalFlag = 1
			}
			plain, err = gcm.Open(nil, nonce, payload[gcm.NonceSize():], chunkAAD(index, finalFlag))
			if err != nil {
				return fmt.Errorf("backup authentication failed: %w", err)
			}
			if isFinal {
				sawFinal = true
				continue
			}
			index++
		} else {
			plain, err = gcm.Open(nil, nonce, payload[gcm.NonceSize():], nil)
			if err != nil {
				return fmt.Errorf("backup authentication failed: %w", err)
			}
		}
		if _, err := w.Write(plain); err != nil {
			return err
		}
	}
}
