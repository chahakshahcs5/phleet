package config

import "testing"

func TestParsePortRange(t *testing.T) {
	def := PortRange{Start: 4100, End: 4999}
	got, err := ParsePortRange("", def)
	if err != nil || got != def {
		t.Fatalf("empty range = (%+v, %v), want (%+v, nil)", got, err, def)
	}
	got, err = ParsePortRange("5000-5100", def)
	if err != nil || got.Start != 5000 || got.End != 5100 {
		t.Fatalf("5000-5100 = (%+v, %v)", got, err)
	}
	for _, bad := range []string{"5000", "5100-5000", "0-100", "100-70000", "abc-def"} {
		if _, err := ParsePortRange(bad, def); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func TestConfigRangeDefaults(t *testing.T) {
	var c *Config
	if c.ResolvedAppPorts() != DefaultAppPortRange {
		t.Fatalf("nil app ports = %+v", c.ResolvedAppPorts())
	}
	if c.ResolvedBridgePorts() != DefaultBridgePortRange {
		t.Fatalf("nil bridge ports = %+v", c.ResolvedBridgePorts())
	}
	if c.ResolvedRelayPorts() != DefaultRelayPortRange {
		t.Fatalf("nil relay ports = %+v", c.ResolvedRelayPorts())
	}
	if c.ResolvedTermuxHome() != DefaultTermuxHome {
		t.Fatalf("nil termux home = %q", c.ResolvedTermuxHome())
	}
}
