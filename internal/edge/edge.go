// Package edge holds provider-agnostic edge/ingress configuration shared
// between phleetd, the CLI and the HTTP API. It supports both "direct" mode
// (e.g. Caddy terminating TLS in front of phleetd on a VPS) and legacy
// "cloudflare" mode (cloudflared tunnel configured via cloudflare.json).
package edge

import (
	"encoding/json"
	"os"
	"strings"
	"time"
)

const (
	ModeDirect     = "direct"
	ModeCloudflare = "cloudflare"
)

// PinnedPort requests a specific public port from tunnel-gate for a
// standardized service (e.g. DNS on udp/53 or SSH on tcp/22). Requires
// allowSpecificPorts on the gateway app registration.
type PinnedPort struct {
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
}

type Config struct {
	Mode        string                `json:"mode"`                  // "direct" or "cloudflare"
	Domain      string                `json:"domain"`                // e.g. "example.com"
	PanelHost   string                `json:"panelHost,omitempty"`   // e.g. "example.com" (apex) or "panel.example.com"
	PublicURL   string                `json:"publicUrl,omitempty"`   // e.g. "https://example.com"
	LocalURL    string                `json:"localUrl,omitempty"`    // e.g. "http://127.0.0.1:8080"
	TrustCFIP   *bool                 `json:"trustCfIp,omitempty"`   // defaults false in direct, true in cloudflare
	OwnerPrefix *bool                 `json:"ownerPrefix,omitempty"` // defaults true in direct, false in cloudflare
	PinnedPorts map[string]PinnedPort `json:"pinnedPorts,omitempty"` // optional service/addon -> fixed public port
	UpdatedAt   int64                 `json:"updatedAt,omitempty"`
}

func NormalizeMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ModeDirect:
		return ModeDirect
	case ModeCloudflare:
		return ModeCloudflare
	default:
		return ""
	}
}

func NormalizeDomain(raw string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimSuffix(raw, ".")))
}

func NormalizePanelHost(domain, raw string) string {
	d := NormalizeDomain(domain)
	p := NormalizeDomain(raw)
	if p == "" {
		return d
	}
	if p == "@" {
		return d
	}
	if !strings.Contains(p, ".") && d != "" {
		return p + "." + d
	}
	return p
}

func (c Config) ResolvedMode() string {
	if m := NormalizeMode(c.Mode); m != "" {
		return m
	}
	return ModeDirect
}

func (c Config) ResolvedPanelHost() string {
	return NormalizePanelHost(c.Domain, c.PanelHost)
}

func (c Config) ResolvedPublicURL() string {
	if u := strings.TrimSpace(c.PublicURL); u != "" {
		return strings.TrimRight(u, "/")
	}
	if h := c.ResolvedPanelHost(); h != "" {
		return "https://" + h
	}
	return ""
}

func (c Config) ShouldTrustCFIP() bool {
	if c.TrustCFIP != nil {
		return *c.TrustCFIP
	}
	return c.ResolvedMode() == ModeCloudflare
}

func (c Config) ShouldPrefixOwner() bool {
	if c.OwnerPrefix != nil {
		return *c.OwnerPrefix
	}
	return c.ResolvedMode() == ModeDirect
}

func LoadConfig(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

func SaveConfig(path string, c Config) error {
	c.UpdatedAt = time.Now().Unix()
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}
