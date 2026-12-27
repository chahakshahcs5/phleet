//go:build linux

package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type dohServer struct {
	endpoint string
	dialAddr string
	client   *http.Client
}

var defaultDoHServers = []dohServer{
	{endpoint: "https://1.1.1.1/dns-query", dialAddr: "1.1.1.1:443"},
	{endpoint: "https://dns.google/resolve", dialAddr: "8.8.8.8:443"},
}

var (
	dohClientsMu sync.Mutex
	dohClients   = map[string]*http.Client{}
	dohCfgOnce   sync.Once
	dohCfgCached []dohServer
)

func dohClientFor(dialAddr string) *http.Client {
	dohClientsMu.Lock()
	defer dohClientsMu.Unlock()
	if c, ok := dohClients[dialAddr]; ok {
		return c
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			d := net.Dialer{Timeout: 5 * time.Second}
			return d.DialContext(ctx, "tcp", dialAddr)
		},
		TLSHandshakeTimeout: 6 * time.Second,
		IdleConnTimeout:     60 * time.Second,
		MaxIdleConnsPerHost: 2,
		ForceAttemptHTTP2:   true,
	}
	c := &http.Client{Transport: tr, Timeout: 8 * time.Second}
	dohClients[dialAddr] = c
	return c
}

// configuredDoHServers reads optional comma-separated entries from
// PHLEET_DOH_SERVERS in the form "https://host/path[@ip:port]".
func configuredDoHServers() []dohServer {
	raw := strings.TrimSpace(os.Getenv("PHLEET_DOH_SERVERS"))
	if raw == "" {
		return defaultDoHServers
	}
	var out []dohServer
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		endpoint, dialAddr := entry, ""
		if idx := strings.LastIndex(entry, "@"); idx > 0 {
			endpoint = strings.TrimSpace(entry[:idx])
			dialAddr = strings.TrimSpace(entry[idx+1:])
		}
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			continue
		}
		if dialAddr == "" {
			dialAddr = u.Host
			if _, _, err := net.SplitHostPort(dialAddr); err != nil {
				dialAddr = net.JoinHostPort(u.Hostname(), "443")
			}
		}
		out = append(out, dohServer{endpoint: endpoint, dialAddr: dialAddr})
	}
	if len(out) == 0 {
		return defaultDoHServers
	}
	return out
}

func getDoHServers() []dohServer {
	dohCfgOnce.Do(func() {
		dohCfgCached = configuredDoHServers()
	})
	return dohCfgCached
}

var dnsDebug = os.Getenv("PHLEET_DNS_DEBUG") != ""

func dnsLogf(format string, args ...any) {
	if dnsDebug {
		fmt.Fprintf(os.Stderr, "phleet dns: "+format+"\n", args...)
	}
}

// Termux on Android has no /etc/resolv.conf and Go's pure resolver cannot use
// Android's netd DNS proxy. Direct IP traffic and TLS work, so we resolve
// hostnames with DNS-over-HTTPS (Cloudflare, then Google) and cache the answer.
type dohDialer struct {
	mu    sync.Mutex
	cache map[string]cacheEntry
	dial  net.Dialer
}

type cacheEntry struct {
	ips []net.IP
	exp time.Time
}

func newDoHHTTPClient() *http.Client {
	d := &dohDialer{
		cache: map[string]cacheEntry{},
		dial:  net.Dialer{Timeout: 10 * time.Second, KeepAlive: 20 * time.Second},
	}
	return &http.Client{
		Transport: &http.Transport{
			DialContext:           d.DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
			IdleConnTimeout:       90 * time.Second,
			ForceAttemptHTTP2:     true,
		},
	}
}

func (d *dohDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return d.dial.DialContext(ctx, network, addr)
	}
	if net.ParseIP(host) != nil {
		return d.dial.DialContext(ctx, network, addr)
	}
	ips := d.lookup(ctx, host)
	var lastErr error
	for _, ip := range ips {
		c, err := d.dial.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return c, nil
		}
		lastErr = err
	}
	// Last resort: the system resolver.
	if c, err := d.dial.DialContext(ctx, network, addr); err == nil {
		return c, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no addresses for %s", host)
	}
	return nil, lastErr
}

func (d *dohDialer) lookup(ctx context.Context, host string) []net.IP {
	d.mu.Lock()
	if e, ok := d.cache[host]; ok && time.Now().Before(e.exp) {
		d.mu.Unlock()
		return e.ips
	}
	d.mu.Unlock()

	servers := getDoHServers()
	var ips []net.IP
	for _, qtype := range []string{"A", "AAAA"} {
		for _, srv := range servers {
			ips = dohQuery(ctx, srv.endpoint, srv.dialAddr, host, qtype)
			if len(ips) > 0 {
				break
			}
		}
		if len(ips) > 0 {
			break
		}
	}
	dnsLogf("lookup %s -> %v", host, ips)
	now := time.Now()
	d.mu.Lock()
	if len(d.cache) > 512 {
		for k, e := range d.cache {
			if now.After(e.exp) {
				delete(d.cache, k)
			}
		}
	}
	if len(ips) > 0 {
		d.cache[host] = cacheEntry{ips: ips, exp: now.Add(5 * time.Minute)}
	} else {
		// Do not repeat three slow DoH queries on every reconnect attempt.
		d.cache[host] = cacheEntry{exp: now.Add(30 * time.Second)}
	}
	d.mu.Unlock()
	return ips
}

func dohQuery(parent context.Context, endpoint, dialAddr, host, qtype string) []net.IP {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	client := dohClientFor(dialAddr)
	u := endpoint + "?name=" + url.QueryEscape(host) + "&type=" + url.QueryEscape(qtype)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", "application/dns-json")
	resp, err := client.Do(req)
	if err != nil {
		dnsLogf("%s: %v", endpoint, err)
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		dnsLogf("%s: http %d", endpoint, resp.StatusCode)
		return nil
	}
	var body struct {
		Status int `json:"Status"`
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil || body.Status != 0 {
		dnsLogf("%s: decode status=%d err=%v", endpoint, body.Status, err)
		return nil
	}
	out := make([]net.IP, 0, len(body.Answer))
	for _, a := range body.Answer {
		if ip := net.ParseIP(a.Data); ip != nil {
			out = append(out, ip)
		}
	}
	return out
}
