//go:build linux

package agent

import (
	"net"
	"testing"
)

func TestProcNetContainsUDPPort(t *testing.T) {
	// local_address 0100007F:14E9 -> 127.0.0.1:5353 (0x14E9)
	content := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode ref pointer drops
   0: 0100007F:14E9 00000000:0000 07 00000000:00000000 00:00000000 00000000  1000        0 12345 2 0000000000000000 0
`
	if !procNetContainsUDPPort(content, 5353) {
		t.Fatal("expected port 5353 to be detected")
	}
	if procNetContainsUDPPort(content, 5354) {
		t.Fatal("port 5354 should not be detected")
	}
}

func TestUDPPortListening(t *testing.T) {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := pc.LocalAddr().(*net.UDPAddr).Port
	ok, detail := udpPortListening(port)
	if !ok {
		t.Fatalf("bound UDP port %d reported not listening: %s", port, detail)
	}
	_ = pc.Close()
	ok, detail = udpPortListening(port)
	if ok {
		t.Fatalf("closed UDP port %d still reported listening: %s", port, detail)
	}
}
