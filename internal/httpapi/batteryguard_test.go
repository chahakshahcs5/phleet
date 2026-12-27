package httpapi

import "testing"

func TestValidatePlugURL(t *testing.T) {
	for _, ok := range []string{"http://192.168.1.50/relay/0?turn=on", "https://ha.example.com/api/webhook/abc"} {
		if _, err := validatePlugURL(ok); err != nil {
			t.Fatalf("expected %q valid, got %v", ok, err)
		}
	}
	for _, bad := range []string{"ftp://192.168.1.1/x", "http://127.0.0.1:8080/api/me", "http://localhost/test", "http://[::1]/test"} {
		if _, err := validatePlugURL(bad); err == nil {
			t.Fatalf("expected %q rejected", bad)
		}
	}
}

func TestBatteryGuardDecision(t *testing.T) {
	g := storedBatteryGuard{Enabled: true, LowPct: 30, HighPct: 80}
	if got := batteryGuardDecision(25, g, 1000); got != "on" {
		t.Fatalf("25%% = %q, want on", got)
	}
	if got := batteryGuardDecision(55, g, 1000); got != "" {
		t.Fatalf("55%% = %q, want empty", got)
	}
	if got := batteryGuardDecision(85, g, 1000); got != "off" {
		t.Fatalf("85%% = %q, want off", got)
	}
	g.LastAction = "on"
	g.LastAt = 1000
	if got := batteryGuardDecision(25, g, 1060); got != "" {
		t.Fatalf("expected debounce within 120s, got %q", got)
	}
	if got := batteryGuardDecision(25, g, 1130); got != "on" {
		t.Fatalf("expected retry after 120s, got %q", got)
	}
}
