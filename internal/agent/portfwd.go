package agent

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"
)

// loopbackForwarder bridges 127.0.0.1:<hostPort> -> <target> for container
// runtimes that share the host network namespace (udocker P2 / ruri). It stays
// idle if the container binds hostPort directly, and never forwards to a
// containerPort target that was already occupied before the container started.
type loopbackForwarder struct {
	cancel context.CancelFunc
	done   chan struct{}

	mu    sync.Mutex
	ln    net.Listener
	conns map[net.Conn]struct{}
}

func loopbackCandidates(port int) []string {
	return []string{
		fmt.Sprintf("127.0.0.1:%d", port),
		fmt.Sprintf("[::1]:%d", port),
	}
}

func tcpReachable(addr string, timeout time.Duration) bool {
	c, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func snapshotOpenTargets(containerPort int) map[string]bool {
	open := map[string]bool{}
	for _, addr := range loopbackCandidates(containerPort) {
		if tcpReachable(addr, 150*time.Millisecond) {
			open[addr] = true
		}
	}
	return open
}

func startLoopbackForwarder(parent context.Context, slug string, hostPort, containerPort int, alreadyOpen map[string]bool, log *slog.Logger) *loopbackForwarder {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	f := &loopbackForwarder{
		cancel: cancel,
		done:   make(chan struct{}),
		conns:  map[net.Conn]struct{}{},
	}
	go f.run(ctx, slug, hostPort, containerPort, alreadyOpen, log)
	return f
}

func (f *loopbackForwarder) run(ctx context.Context, slug string, hostPort, containerPort int, alreadyOpen map[string]bool, log *slog.Logger) {
	defer close(f.done)
	listenAddr := fmt.Sprintf("127.0.0.1:%d", hostPort)
	candidates := loopbackCandidates(containerPort)
	warnedConflict := false
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		if tcpReachable(listenAddr, 100*time.Millisecond) {
			// Container bound hostPort directly (via env var or docker -p).
			return
		}
		target := ""
		for _, cand := range candidates {
			if tcpReachable(cand, 100*time.Millisecond) {
				if alreadyOpen[cand] {
					if !warnedConflict && log != nil {
						log.Warn("container port already occupied before start; refusing to forward",
							"slug", slug, "hostPort", hostPort, "target", cand)
						warnedConflict = true
					}
					continue
				}
				target = cand
				break
			}
		}
		if target != "" {
			ln, err := net.Listen("tcp", listenAddr)
			if err != nil {
				// Another listener claimed hostPort between probe and bind.
				if tcpReachable(listenAddr, 100*time.Millisecond) {
					return
				}
				if log != nil {
					log.Warn("loopback forwarder listen failed", "slug", slug, "listen", listenAddr, "err", err)
				}
			} else {
				f.mu.Lock()
				if ctx.Err() != nil {
					f.mu.Unlock()
					_ = ln.Close()
					return
				}
				f.ln = ln
				f.mu.Unlock()
				if log != nil {
					log.Info("loopback port forwarder active", "slug", slug, "listen", listenAddr, "target", target)
				}
				f.serve(ctx, ln, target)
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (f *loopbackForwarder) serve(ctx context.Context, ln net.Listener, target string) {
	for {
		in, err := ln.Accept()
		if err != nil {
			return
		}
		f.trackConn(in, true)
		go func(src net.Conn) {
			defer f.trackConn(src, false)
			defer src.Close()
			dialer := net.Dialer{Timeout: 3 * time.Second}
			dst, err := dialer.DialContext(ctx, "tcp", target)
			if err != nil {
				return
			}
			f.trackConn(dst, true)
			defer f.trackConn(dst, false)
			defer dst.Close()
			relayTCP(src, dst)
		}(in)
	}
}

func (f *loopbackForwarder) trackConn(c net.Conn, add bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if add {
		f.conns[c] = struct{}{}
	} else {
		delete(f.conns, c)
	}
}

func (f *loopbackForwarder) close() {
	if f == nil {
		return
	}
	f.cancel()
	f.mu.Lock()
	ln := f.ln
	f.ln = nil
	conns := make([]net.Conn, 0, len(f.conns))
	for c := range f.conns {
		conns = append(conns, c)
	}
	f.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	for _, c := range conns {
		_ = c.Close()
	}
	<-f.done
}

func relayTCP(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	pipe := func(dst, src net.Conn) {
		defer wg.Done()
		_, _ = io.Copy(dst, src)
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}
	go pipe(a, b)
	go pipe(b, a)
	wg.Wait()
}
