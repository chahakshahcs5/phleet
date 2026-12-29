package httpapi

import (
	"context"
	"net"
	"net/http"
	"strings"
	"time"

	"phleet/internal/model"
)

// responseRecorder captures what the project proxy sent upstream. It is only
// used for non-upgrade requests; WebSocket sessions bypass it because
// bridgeUpgrade hijacks the connection.
type responseRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (r *responseRecorder) WriteHeader(code int) {
	if r.wroteHeader {
		return
	}
	r.status = code
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(code)
}

func (r *responseRecorder) Write(p []byte) (int, error) {
	if !r.wroteHeader {
		r.status = http.StatusOK
		r.wroteHeader = true
	}
	n, err := r.ResponseWriter.Write(p)
	r.bytes += int64(n)
	return n, err
}

func (r *responseRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *responseRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) requestLogLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case l := <-s.reqLogCh:
			if err := s.st.InsertRequestLog(l); err != nil {
				s.log.Debug("request log", "err", err)
			}
		}
	}
}

func (s *Server) logRequest(l model.RequestLog) {
	select {
	case s.reqLogCh <- l:
	default:
		// Observability must never back-pressure the proxy. Dropping is the
		// right failure mode under load.
	}
}

func websocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket")
}

func isTrustedProxy(remoteAddr string) bool {
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	return isPrivateHost(normalizeHost(host)) || strings.EqualFold(normalizeHost(host), "localhost")
}

func requestIP(r *http.Request) string {
	return requestIPFor(r, true)
}

func (s *Server) requestIP(r *http.Request) string {
	return requestIPFor(r, s.TrustCFIP())
}

func requestIPFor(r *http.Request, trustCFIP bool) string {
	// Only trust forwarded IP headers when the peer is a local/private proxy
	// (such as Caddy or cloudflared on loopback). Only trust CF-Connecting-IP
	// when running behind Cloudflare, so direct/Caddy clients cannot spoof it
	// to bypass login rate limiting or IP allowlists.
	if isTrustedProxy(r.RemoteAddr) {
		if trustCFIP {
			if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); v != "" {
				if ip := net.ParseIP(v); ip != nil {
					return ip.String()
				}
			}
		}
		if v := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); v != "" {
			if i := strings.IndexByte(v, ','); i >= 0 {
				v = v[:i]
			}
			if ip := net.ParseIP(strings.TrimSpace(v)); ip != nil {
				return ip.String()
			}
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func requestPath(r *http.Request) string {
	p := r.URL.RequestURI()
	if len(p) > 512 {
		p = p[:512] + "…"
	}
	return p
}

func (s *Server) recordRequest(projectID, serverID string, r *http.Request, status int, bytes int64, started time.Time) {
	if status == 0 {
		status = http.StatusBadGateway
	}
	s.logRequest(model.RequestLog{
		ProjectID: projectID, ServerID: serverID, TS: time.Now().Unix(),
		Method: r.Method, Path: requestPath(r), Status: status, Bytes: bytes,
		DurationMS: time.Since(started).Milliseconds(),
		Host:       r.Host, IP: s.requestIP(r),
	})
}
