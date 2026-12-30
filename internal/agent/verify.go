//go:build linux

package agent

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"phleet/internal/agentproto"
)

// handleWorkloadVerify inspects one installed workload live without changing
// it: process state, data directory, loopback listeners and the engine health
// command. It is intentionally read-only and safe to call at any time.
func (a *Agent) handleWorkloadVerify(req agentproto.WorkloadVerifyRequest) agentproto.WorkloadVerifyResponse {
	res := agentproto.WorkloadVerifyResponse{}
	if !slugRe.MatchString(req.Slug) {
		res.Error = "invalid slug"
		return res
	}
	a.appsMu.Lock()
	p := a.apps[req.Slug]
	a.appsMu.Unlock()
	if p == nil {
		res.Error = "workload is not installed on this phone"
		return res
	}
	p.mu.Lock()
	spec := p.spec
	status := p.status
	pid := p.pid
	hasCmd := p.cmd != nil
	hasStatic := p.static != nil
	p.mu.Unlock()

	res.Installed = true
	res.Status = status
	res.PID = pid
	res.DataDir = spec.DataDir
	if st, err := os.Stat(spec.DataDir); err == nil && st.IsDir() {
		res.DataDirExists = true
	}
	res.ProcessRunning = hasCmd || hasStatic || (spec.Embedded && status == "running")
	if !res.ProcessRunning && pid > 0 && processAlive(pid) && status == "running" {
		res.ProcessRunning = true
	}

	for _, cp := range req.CheckPorts {
		if cp.Port <= 0 || cp.Port > 65535 {
			continue
		}
		st := agentproto.VerifyPortStatus{Port: cp.Port, Proto: cp.Proto, Label: cp.Label}
		proto := strings.ToLower(strings.TrimSpace(cp.Proto))
		if proto == "" {
			proto = "tcp"
		}
		switch proto {
		case "both":
			tcpOK := portListening(cp.Port)
			udpOK, udpDetail := udpPortListening(cp.Port)
			st.TCP = boolPtr(tcpOK)
			st.UDP = boolPtr(udpOK)
			st.Listening = tcpOK && udpOK
			st.Detail = fmt.Sprintf("tcp=%t udp=%t (%s)", tcpOK, udpOK, udpDetail)
		case "udp":
			udpOK, detail := udpPortListening(cp.Port)
			st.UDP = boolPtr(udpOK)
			st.Listening = udpOK
			st.Detail = detail
		default:
			tcpOK := portListening(cp.Port)
			st.TCP = boolPtr(tcpOK)
			st.Listening = tcpOK
			if tcpOK {
				st.Detail = fmt.Sprintf("tcp connect 127.0.0.1:%d ok", cp.Port)
			} else {
				st.Detail = fmt.Sprintf("tcp connect 127.0.0.1:%d failed", cp.Port)
			}
		}
		res.Ports = append(res.Ports, st)
	}

	if strings.TrimSpace(spec.HealthCmd) != "" {
		res.HealthChecked = true
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, a.shPath, "-c", spec.HealthCmd).CombinedOutput()
		res.HealthOK = err == nil
		if len(out) > 0 {
			res.HealthOutput = truncateVerifyOutput(string(out), 2048)
		}
	}
	return res
}

func boolPtr(v bool) *bool { return &v }

func truncateVerifyOutput(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

// udpPortListening checks whether a UDP port is bound on loopback. /proc/net is
// authoritative where readable; on Android/Termux (where /proc/net is denied)
// a bind probe distinguishes an in-use port from a free one.
func udpPortListening(port int) (bool, string) {
	if ok, readable := procNetUDPHasPort(port); readable {
		if ok {
			return true, "bound (proc/net)"
		}
		return false, "not bound (proc/net)"
	}
	pc, err := net.ListenPacket("udp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err == nil {
		_ = pc.Close()
		return false, "port free (bind probe; /proc/net unreadable)"
	}
	return true, "port in use (bind probe; /proc/net unreadable)"
}

func procNetUDPHasPort(port int) (found, readable bool) {
	anyReadable := false
	for _, path := range []string{"/proc/net/udp", "/proc/net/udp6"} {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		anyReadable = true
		if procNetContainsUDPPort(string(b), port) {
			return true, true
		}
	}
	return false, anyReadable
}

func procNetContainsUDPPort(content string, port int) bool {
	want := strconv.FormatInt(int64(port), 16)
	for i, line := range strings.Split(content, "\n") {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		parts := strings.Split(fields[1], ":")
		if len(parts) != 2 {
			continue
		}
		got := strings.TrimLeft(strings.ToLower(parts[1]), "0")
		if got == "" {
			got = "0"
		}
		if got == want {
			return true
		}
	}
	return false
}
