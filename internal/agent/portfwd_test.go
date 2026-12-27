package agent

import (
	"context"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func reserveFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestLoopbackForwarderRelaysAfterTargetStarts(t *testing.T) {
	hostPort := reserveFreePort(t)
	cPort := reserveFreePort(t)
	openBefore := snapshotOpenTargets(cPort)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fwd := startLoopbackForwarder(ctx, "demo", hostPort, cPort, openBefore, nil)
	defer fwd.close()

	// Start the simulated container listener after the forwarder begins watching.
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", cPort))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()

	var conn net.Conn
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		conn, err = net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", hostPort), 200*time.Millisecond)
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("forwarder did not bind host port %d: %v", hostPort, err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "ping" {
		t.Fatalf("got %q, want %q", string(buf), "ping")
	}
}

func TestLoopbackForwarderSkipsPreexistingTarget(t *testing.T) {
	hostPort := reserveFreePort(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cPort := ln.Addr().(*net.TCPAddr).Port

	openBefore := snapshotOpenTargets(cPort)
	if !openBefore[fmt.Sprintf("127.0.0.1:%d", cPort)] {
		t.Fatal("expected pre-existing target to be snapshotted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	fwd := startLoopbackForwarder(ctx, "demo", hostPort, cPort, openBefore, nil)
	time.Sleep(600 * time.Millisecond)
	if tcpReachable(fmt.Sprintf("127.0.0.1:%d", hostPort), 150*time.Millisecond) {
		cancel()
		fwd.close()
		t.Fatal("forwarder should not bind when container port was already open before start")
	}
	cancel()
	fwd.close()
}

func TestLoopbackForwarderIdleWhenHostPortBound(t *testing.T) {
	hostLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer hostLn.Close()
	hostPort := hostLn.Addr().(*net.TCPAddr).Port
	cPort := reserveFreePort(t)

	fwd := startLoopbackForwarder(context.Background(), "demo", hostPort, cPort, nil, nil)
	select {
	case <-fwd.done:
	case <-time.After(2 * time.Second):
		fwd.close()
		t.Fatal("expected forwarder to exit immediately when host port is already bound")
	}
}
