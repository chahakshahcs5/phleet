package main

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"phleet/internal/config"
	"phleet/internal/store"
)

const recoveryMagic = "PHLEETRK1"

func recoveryKey(pass string, salt []byte) []byte {
	const iter = 210_000
	var block [4]byte
	binary.BigEndian.PutUint32(block[:], 1)
	mac := hmac.New(sha256.New, []byte(pass))
	mac.Write(salt)
	mac.Write(block[:])
	u := mac.Sum(nil)
	t := make([]byte, len(u))
	copy(t, u)
	for i := 1; i < iter; i++ {
		mac = hmac.New(sha256.New, []byte(pass))
		mac.Write(u)
		u = mac.Sum(nil)
		for j := range t {
			t[j] ^= u[j]
		}
	}
	return t
}

func encryptRecovery(pass string, plain []byte) ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key := recoveryKey(pass, salt)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plain, []byte(recoveryMagic))
	out := make([]byte, 0, len(recoveryMagic)+len(salt)+len(nonce)+len(ct))
	out = append(out, recoveryMagic...)
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, ct...)
	return out, nil
}

func decryptRecovery(pass string, blob []byte) ([]byte, error) {
	minLen := len(recoveryMagic) + 16 + 12 + 16
	if len(blob) < minLen || string(blob[:len(recoveryMagic)]) != recoveryMagic {
		return nil, fmt.Errorf("invalid recovery bundle format")
	}
	salt := blob[len(recoveryMagic) : len(recoveryMagic)+16]
	nonce := blob[len(recoveryMagic)+16 : len(recoveryMagic)+28]
	ct := blob[len(recoveryMagic)+28:]
	block, err := aes.NewCipher(recoveryKey(pass, salt))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ct, []byte(recoveryMagic))
}

func recoveryCommand(args []string) int {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: phleet recovery <export|import> [flags]")
		return 2
	}
	switch args[0] {
	case "export":
		fs := flag.NewFlagSet("recovery export", flag.ExitOnError)
		dataDir := fs.String("data", config.DefaultDataDir(), "data directory")
		out := fs.String("out", "", "output recovery bundle path")
		pass := fs.String("passphrase", os.Getenv("PHLEET_RECOVERY_PASSPHRASE"), "passphrase (or PHLEET_RECOVERY_PASSPHRASE)")
		_ = fs.Parse(args[1:])
		if len(*pass) < 12 {
			fmt.Fprintln(os.Stderr, "error: passphrase must be at least 12 characters")
			return 2
		}
		if *out == "" {
			*out = filepath.Join(*dataDir, "backups", "recovery-"+time.Now().Format("20060102-150405")+".rk")
		}
		cfg, err := config.Load(*dataDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for _, name := range []string{config.AdminFile, config.AgentFile, config.KeyFile, config.SigningKeyFile, config.UpdateKeyFile, "cloudflare.json"} {
			p := filepath.Join(cfg.DataDir, name)
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			f, _ := zw.Create(name)
			_, _ = f.Write(b)
		}
		dbTmp := filepath.Join(cfg.DataDir, ".recovery-db.tmp")
		_ = os.Remove(dbTmp)
		if st, err := store.Open(cfg.DBPath()); err == nil {
			if err := st.Backup(dbTmp); err == nil {
				if b, err := os.ReadFile(dbTmp); err == nil {
					f, _ := zw.Create("phleet.db")
					_, _ = f.Write(b)
				}
			}
			_ = st.Close()
		}
		_ = os.Remove(dbTmp)
		_ = zw.Close()

		enc, err := encryptRecovery(*pass, buf.Bytes())
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		if err := os.MkdirAll(filepath.Dir(*out), 0o700); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		if err := os.WriteFile(*out, enc, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Println(*out)
		return 0
	case "import":
		fs := flag.NewFlagSet("recovery import", flag.ExitOnError)
		in := fs.String("in", "", "recovery bundle path")
		outDir := fs.String("out", "", "destination data directory")
		pass := fs.String("passphrase", os.Getenv("PHLEET_RECOVERY_PASSPHRASE"), "passphrase (or PHLEET_RECOVERY_PASSPHRASE)")
		_ = fs.Parse(args[1:])
		if *in == "" || *outDir == "" || *pass == "" {
			fmt.Fprintln(os.Stderr, "error: -in, -out and -passphrase are required")
			return 2
		}
		blob, err := os.ReadFile(*in)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		plain, err := decryptRecovery(*pass, blob)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		zr, err := zip.NewReader(bytes.NewReader(plain), int64(len(plain)))
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		if err := os.MkdirAll(*outDir, 0o700); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		for _, f := range zr.File {
			base := filepath.Base(f.Name)
			rc, err := f.Open()
			if err != nil {
				continue
			}
			data, _ := io.ReadAll(rc)
			_ = rc.Close()
			if err := os.WriteFile(filepath.Join(*outDir, base), data, 0o600); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				return 1
			}
			fmt.Println("restored", base)
		}
		return 0
	default:
		fmt.Fprintln(os.Stderr, "usage: phleet recovery <export|import> [flags]")
		return 2
	}
}

func cliAPIRequest(dataDir, local, method, path string, body any) ([]byte, int, error) {
	cfg, err := config.Load(dataDir)
	if err != nil {
		return nil, 0, err
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, strings.TrimRight(local, "/")+path, rdr)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.AdminToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return raw, resp.StatusCode, nil
}

func cliProjects(args []string) int {
	fs := flag.NewFlagSet("projects", flag.ExitOnError)
	dataDir := fs.String("data", config.DefaultDataDir(), "data directory")
	local := fs.String("local", "http://127.0.0.1:8080", "local control plane URL")
	_ = fs.Parse(args)
	raw, code, err := cliAPIRequest(*dataDir, *local, http.MethodGet, "/api/projects", nil)
	if err != nil || code >= 300 {
		fmt.Fprintf(os.Stderr, "error: %v (%d) %s\n", err, code, string(raw))
		return 1
	}
	var res struct {
		Projects []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Kind     string `json:"kind"`
			Hostname string `json:"hostname"`
		} `json:"projects"`
	}
	_ = json.Unmarshal(raw, &res)
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tKIND\tHOST")
	for _, p := range res.Projects {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", p.ID, p.Name, p.Kind, p.Hostname)
	}
	_ = tw.Flush()
	return 0
}

func cliAddons(args []string) int {
	fs := flag.NewFlagSet("addons", flag.ExitOnError)
	dataDir := fs.String("data", config.DefaultDataDir(), "data directory")
	local := fs.String("local", "http://127.0.0.1:8080", "local control plane URL")
	_ = fs.Parse(args)
	raw, code, err := cliAPIRequest(*dataDir, *local, http.MethodGet, "/api/addons", nil)
	if err != nil || code >= 300 {
		fmt.Fprintf(os.Stderr, "error: %v (%d) %s\n", err, code, string(raw))
		return 1
	}
	var res struct {
		Addons []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Engine string `json:"engine"`
			Status string `json:"status"`
		} `json:"addons"`
	}
	_ = json.Unmarshal(raw, &res)
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tENGINE\tSTATUS")
	for _, a := range res.Addons {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", a.ID, a.Name, a.Engine, a.Status)
	}
	_ = tw.Flush()
	return 0
}

func cliBackupRemote(args []string) int {
	fs := flag.NewFlagSet("backup-remote", flag.ExitOnError)
	dataDir := fs.String("data", config.DefaultDataDir(), "data directory")
	local := fs.String("local", "http://127.0.0.1:8080", "local control plane URL")
	syncNow := fs.Bool("sync", false, "queue uploads for pending backups")
	_ = fs.Parse(args)
	method, path := http.MethodGet, "/api/backup-remote"
	if *syncNow {
		method, path = http.MethodPost, "/api/backup-remote/sync"
	}
	raw, code, err := cliAPIRequest(*dataDir, *local, method, path, nil)
	if err != nil || code >= 300 {
		fmt.Fprintf(os.Stderr, "error: %v (%d) %s\n", err, code, string(raw))
		return 1
	}
	fmt.Println(string(raw))
	return 0
}

func cliUpdate(args []string) int {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	dataDir := fs.String("data", config.DefaultDataDir(), "data directory")
	local := fs.String("local", "http://127.0.0.1:8080", "local control plane URL")
	_ = fs.Parse(args)
	raw, code, err := cliAPIRequest(*dataDir, *local, http.MethodPost, "/api/servers/update", map[string]any{})
	if err != nil || code >= 300 {
		fmt.Fprintf(os.Stderr, "error: %v (%d) %s\n", err, code, string(raw))
		return 1
	}
	fmt.Println(string(raw))
	return 0
}
