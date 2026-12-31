// Package config resolves the data directory and the long-lived secrets used
// by the control plane.
package config

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Version is injected at release build time via -ldflags "-X phleet/internal/config.Version=...".
var Version = "0.18.14"

const (
	AdminFile = "admin_token"
	AgentFile = "agent_token"
	// KeyFile is the data-encryption key used for env, secret files, TOTP and
	// backups. The name is historical; SigningKeyFile is separate so rotating
	// one does not make the other's data unreadable.
	KeyFile        = "session.key"
	SigningKeyFile = "signing.key"
	UpdateKeyFile  = "update.key"
	// SessionEpochSetting is a database value included in admin-token
	// sessions; bumping it revokes every existing admin session immediately.
	SessionEpochSetting = "session_epoch"

	DefaultTermuxHome = "/data/data/com.termux/files/home"
)

// PortRange is an inclusive TCP port allocation range.
type PortRange struct {
	Start int
	End   int
}

var (
	DefaultAppPortRange       = PortRange{Start: 4100, End: 4999}
	DefaultBridgePortRange    = PortRange{Start: 15400, End: 16499}
	DefaultRelayPortRange     = PortRange{Start: 16500, End: 17499}
	DefaultPublicTCPPortRange = PortRange{Start: 20000, End: 20499}
	DefaultPublicUDPPortRange = PortRange{Start: 20500, End: 20999}
)

// ParsePortRange parses "start-end" (inclusive) into a PortRange. An empty
// string returns def.
func ParsePortRange(spec string, def PortRange) (PortRange, error) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return def, nil
	}
	parts := strings.SplitN(s, "-", 2)
	if len(parts) != 2 {
		return PortRange{}, fmt.Errorf("invalid port range %q (expected start-end)", spec)
	}
	start, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return PortRange{}, fmt.Errorf("invalid port range start in %q: %w", spec, err)
	}
	end, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return PortRange{}, fmt.Errorf("invalid port range end in %q: %w", spec, err)
	}
	if start < 1 || end > 65535 || start > end {
		return PortRange{}, fmt.Errorf("port range %q out of bounds (1-65535, start<=end)", spec)
	}
	return PortRange{Start: start, End: end}, nil
}

func DefaultDataDir() string {
	if runtime.GOOS == "windows" {
		if p := os.Getenv("ProgramData"); p != "" {
			return filepath.Join(p, "phleet")
		}
	}
	if p := os.Getenv("PHLEET_HOME"); p != "" {
		return p
	}
	if p, err := os.UserConfigDir(); err == nil {
		return filepath.Join(p, "phleet")
	}
	return filepath.Join(os.TempDir(), "phleet")
}

type Config struct {
	DataDir        string
	Addr           string
	PublicURL      string
	BridgeLAN      bool
	StorageMaxBody int64
	AppPorts       PortRange
	BridgePorts    PortRange
	RelayPorts     PortRange
	PublicTCPPorts PortRange
	PublicUDPPorts PortRange
	TermuxHome     string
	AdminToken     string
	AgentToken     string
	SessionKey     []byte
	SigningKey     []byte
	ServerSecret   string
	UpdateKey      ed25519.PrivateKey
}

func (c *Config) ResolvedAppPorts() PortRange {
	if c != nil && c.AppPorts.Start > 0 && c.AppPorts.End >= c.AppPorts.Start {
		return c.AppPorts
	}
	return DefaultAppPortRange
}

func (c *Config) ResolvedBridgePorts() PortRange {
	if c != nil && c.BridgePorts.Start > 0 && c.BridgePorts.End >= c.BridgePorts.Start {
		return c.BridgePorts
	}
	return DefaultBridgePortRange
}

func (c *Config) ResolvedRelayPorts() PortRange {
	if c != nil && c.RelayPorts.Start > 0 && c.RelayPorts.End >= c.RelayPorts.Start {
		return c.RelayPorts
	}
	return DefaultRelayPortRange
}

func (c *Config) ResolvedPublicTCPPorts() PortRange {
	if c != nil && c.PublicTCPPorts.Start > 0 && c.PublicTCPPorts.End >= c.PublicTCPPorts.Start {
		return c.PublicTCPPorts
	}
	return DefaultPublicTCPPortRange
}

func (c *Config) ResolvedPublicUDPPorts() PortRange {
	if c != nil && c.PublicUDPPorts.Start > 0 && c.PublicUDPPorts.End >= c.PublicUDPPorts.Start {
		return c.PublicUDPPorts
	}
	return DefaultPublicUDPPortRange
}

func (c *Config) ResolvedTermuxHome() string {
	if c != nil && strings.TrimSpace(c.TermuxHome) != "" {
		return strings.TrimSpace(c.TermuxHome)
	}
	return DefaultTermuxHome
}

// Load ensures the data directory and secrets exist. Existing secrets are
// never rotated automatically: agents and browsers would break.
func Load(dataDir string) (*Config, error) {
	if dataDir == "" {
		dataDir = DefaultDataDir()
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	hardenDataDir(dataDir)
	admin, err := readOrCreate(filepath.Join(dataDir, AdminFile), 32)
	if err != nil {
		return nil, err
	}
	agent, err := readOrCreate(filepath.Join(dataDir, AgentFile), 32)
	if err != nil {
		return nil, err
	}
	key, err := readOrCreate(filepath.Join(dataDir, KeyFile), 64)
	if err != nil {
		return nil, err
	}
	signingKey, err := readOrCreate(filepath.Join(dataDir, SigningKeyFile), 64)
	if err != nil {
		return nil, err
	}
	updateKey, err := loadOrCreateUpdateKey(filepath.Join(dataDir, UpdateKeyFile))
	if err != nil {
		return nil, err
	}
	termuxHome := strings.TrimSpace(os.Getenv("PHLEET_TERMUX_HOME"))
	if termuxHome == "" {
		termuxHome = DefaultTermuxHome
	}
	return &Config{
		DataDir:        dataDir,
		AppPorts:       DefaultAppPortRange,
		BridgePorts:    DefaultBridgePortRange,
		RelayPorts:     DefaultRelayPortRange,
		PublicTCPPorts: DefaultPublicTCPPortRange,
		PublicUDPPorts: DefaultPublicUDPPortRange,
		TermuxHome:     termuxHome,
		AdminToken:     admin,
		AgentToken:     agent,
		SessionKey:     []byte(key),
		SigningKey:     []byte(signingKey),
		UpdateKey:      updateKey,
	}, nil
}

func loadOrCreateUpdateKey(path string) (ed25519.PrivateKey, error) {
	if b, err := os.ReadFile(path); err == nil {
		raw, err := hex.DecodeString(strings.TrimSpace(string(b)))
		if err != nil || len(raw) != ed25519.PrivateKeySize {
			return nil, fmt.Errorf("invalid %s", path)
		}
		return ed25519.PrivateKey(raw), nil
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(hex.EncodeToString(priv)+"\n"), 0o600); err != nil {
		return nil, err
	}
	return priv, nil
}

func (c *Config) UpdatePublicKey() string {
	if len(c.UpdateKey) != ed25519.PrivateKeySize {
		return ""
	}
	pub := c.UpdateKey.Public().(ed25519.PublicKey)
	return base64.StdEncoding.EncodeToString(pub)
}

func readOrCreate(path string, bytes int) (string, error) {
	if b, err := os.ReadFile(path); err == nil {
		v := strings.TrimSpace(string(b))
		if v != "" {
			return v, nil
		}
	}
	buf := make([]byte, bytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	v := hex.EncodeToString(buf)
	if err := os.WriteFile(path, []byte(v+"\n"), 0o600); err != nil {
		return "", err
	}
	return v, nil
}

func (c *Config) DBPath() string { return filepath.Join(c.DataDir, "phleet.db") }
func (c *Config) BinDir() string { return filepath.Join(c.DataDir, "bin") }
func (c *Config) CloudflaredConfig() string {
	return filepath.Join(c.DataDir, "cloudflare.json")
}

func (c *Config) EdgeConfig() string {
	return filepath.Join(c.DataDir, "edge.json")
}
