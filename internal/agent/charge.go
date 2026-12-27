//go:build linux

package agent

import (
	"fmt"
	"os"
	"strings"

	"phleet/internal/agentproto"
)

var chargeControlNodes = []struct {
	path     string
	enable   string
	disable  string
	inverted bool
}{
	{path: "/sys/class/power_supply/battery/charging_enabled", enable: "1", disable: "0"},
	{path: "/sys/class/power_supply/battery/battery_charging_enabled", enable: "1", disable: "0"},
	{path: "/sys/class/power_supply/battery/input_suspend", enable: "0", disable: "1", inverted: true},
}

func findChargeNode() (node struct {
	path     string
	enable   string
	disable  string
	inverted bool
}, ok bool) {
	for _, n := range chargeControlNodes {
		if st, err := os.Stat(n.path); err == nil && !st.IsDir() {
			return n, true
		}
	}
	return node, false
}

// chargeControl probes or toggles rooted Android charging sysfs nodes.
func (a *Agent) chargeControl(req agentproto.ChargeControlRequest) (agentproto.ChargeControlResponse, error) {
	node, ok := findChargeNode()
	if !ok {
		return agentproto.ChargeControlResponse{
			Supported: false,
			Message:   "no writable battery charging control node found on this device",
		}, nil
	}
	readState := func() bool {
		b, err := os.ReadFile(node.path)
		if err != nil {
			return false
		}
		v := strings.TrimSpace(string(b))
		return v == node.enable
	}
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "", "status":
		return agentproto.ChargeControlResponse{
			Supported: true,
			Enabled:   readState(),
			Path:      node.path,
		}, nil
	case "enable":
		if err := os.WriteFile(node.path, []byte(node.enable+"\n"), 0o644); err != nil {
			return agentproto.ChargeControlResponse{Supported: true, Path: node.path}, fmt.Errorf("enable charging: %w", err)
		}
		return agentproto.ChargeControlResponse{Supported: true, Enabled: true, Path: node.path, Message: "charging enabled"}, nil
	case "disable":
		if err := os.WriteFile(node.path, []byte(node.disable+"\n"), 0o644); err != nil {
			return agentproto.ChargeControlResponse{Supported: true, Path: node.path}, fmt.Errorf("disable charging: %w", err)
		}
		return agentproto.ChargeControlResponse{Supported: true, Enabled: false, Path: node.path, Message: "charging disabled"}, nil
	default:
		return agentproto.ChargeControlResponse{}, fmt.Errorf("unknown charge action %q", req.Action)
	}
}
