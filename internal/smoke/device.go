package smoke

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"phleet/internal/engines"
)

type DeviceOptions struct {
	URL      string
	Token    string
	Server   string
	Engines  []string
	Timeout  time.Duration
	Keep     bool
	NameBase string
}

type VerifyCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type VerifySnapshot struct {
	OK     bool          `json:"ok"`
	Target string        `json:"target,omitempty"`
	Checks []VerifyCheck `json:"checks"`
}

type DeviceResult struct {
	Engine       string         `json:"engine"`
	Kind         string         `json:"kind"` // service|addon
	Name         string         `json:"name"`
	ResourceID   string         `json:"resourceId,omitempty"`
	Server       string         `json:"server"`
	Status       string         `json:"status"`
	Reason       string         `json:"reason,omitempty"`
	DurationMS   int64          `json:"durationMs"`
	Verification VerifySnapshot `json:"verification,omitempty"`
}

type DeviceReport struct {
	Mode       string         `json:"mode"`
	Server     string         `json:"server"`
	URL        string         `json:"url"`
	StartedAt  int64          `json:"startedAt"`
	FinishedAt int64          `json:"finishedAt"`
	Results    []DeviceResult `json:"results"`
	Summary    Summary        `json:"summary"`
}

type deviceClient struct {
	base  string
	token string
	http  *http.Client
}

func newDeviceClient(base, token string) *deviceClient {
	return &deviceClient{
		base:  strings.TrimRight(strings.TrimSpace(base), "/"),
		token: strings.TrimSpace(token),
		http:  &http.Client{Timeout: 120 * time.Second},
	}
}

func (c *deviceClient) do(method, path string, body any, out any) (int, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return resp.StatusCode, fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

func (c *deviceClient) resolveServer(name string) (id string, caps map[string]any, err error) {
	var res struct {
		Servers []struct {
			ID     string         `json:"id"`
			Name   string         `json:"name"`
			Online bool           `json:"online"`
			Caps   map[string]any `json:"caps"`
		} `json:"servers"`
	}
	if _, err := c.do(http.MethodGet, "/api/servers", nil, &res); err != nil {
		return "", nil, err
	}
	for _, s := range res.Servers {
		if strings.EqualFold(s.Name, strings.TrimSpace(name)) || s.ID == strings.TrimSpace(name) {
			if !s.Online {
				return "", nil, fmt.Errorf("server %q is offline", s.Name)
			}
			return s.ID, s.Caps, nil
		}
	}
	return "", nil, fmt.Errorf("server %q was not found", name)
}

type createdResource struct {
	ID     string
	Name   string
	Kind   string
	Status string
}

type addonEnvelope struct {
	Service *struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Status    string `json:"status"`
		LastError string `json:"lastError"`
	} `json:"service"`
	Addon *struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Status    string `json:"status"`
		LastError string `json:"lastError"`
	} `json:"addon"`
}

func (e addonEnvelope) resource(kind string) (createdResource, bool) {
	if kind == "service" && e.Service != nil {
		return createdResource{ID: e.Service.ID, Name: e.Service.Name, Kind: kind, Status: e.Service.Status}, true
	}
	if kind == "addon" && e.Addon != nil {
		return createdResource{ID: e.Addon.ID, Name: e.Addon.Name, Kind: kind, Status: e.Addon.Status}, true
	}
	return createdResource{}, false
}

func (e addonEnvelope) lastError() string {
	if e.Service != nil {
		return e.Service.LastError
	}
	if e.Addon != nil {
		return e.Addon.LastError
	}
	return ""
}

// RunDevice verifies a curated list of engines on a real phone through a
// running phleet control plane. It creates temporary services/addons, waits
// for provisioning, runs the workload verification API, and cleans up unless
// Keep is set.
func RunDevice(opts DeviceOptions) (DeviceReport, error) {
	started := time.Now().Unix()
	rep := DeviceReport{Mode: "device", Server: opts.Server, URL: opts.URL, StartedAt: started}
	if strings.TrimSpace(opts.URL) == "" || strings.TrimSpace(opts.Token) == "" {
		return rep, fmt.Errorf("URL and token are required for device mode")
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 5 * time.Minute
	}
	client := newDeviceClient(opts.URL, opts.Token)
	serverID, caps, err := client.resolveServer(opts.Server)
	if err != nil {
		return rep, err
	}
	containerRuntime := false
	if v, ok := caps["containerRuntime"].(string); ok && strings.TrimSpace(v) != "" {
		containerRuntime = true
	}
	for i, engID := range opts.Engines {
		engID = strings.ToLower(strings.TrimSpace(engID))
		if engID == "" {
			continue
		}
		res := runDeviceEngine(client, serverID, opts, engID, containerRuntime)
		if res.Name == "" {
			res.Name = fmt.Sprintf("%s-%d", opts.NameBase, i+1)
		}
		rep.Results = append(rep.Results, res)
	}
	rep.FinishedAt = time.Now().Unix()
	rep.Summary = summarizeDevice(rep.Results)
	return rep, nil
}

func summarizeDevice(results []DeviceResult) Summary {
	s := Summary{Total: len(results)}
	for _, r := range results {
		switch r.Status {
		case StatusPass:
			s.Passed++
		case StatusFail:
			s.Failed++
		default:
			s.Skipped++
		}
	}
	return s
}

func runDeviceEngine(c *deviceClient, serverID string, opts DeviceOptions, engID string, containerRuntime bool) (res DeviceResult) {
	started := time.Now()
	res = DeviceResult{Engine: engID, Server: opts.Server}
	defer func() { res.DurationMS = time.Since(started).Milliseconds() }()
	eng, ok := engines.Get(engID)
	if !ok {
		res.Status = StatusFail
		res.Reason = fmt.Sprintf("unknown engine %q", engID)
		return res
	}
	kind := "addon"
	if eng.Service {
		kind = "service"
	}
	res.Kind = kind
	if eng.Test != nil {
		if eng.Test.Manual {
			res.Status = StatusSkip
			res.Reason = "manual setup required"
			return res
		}
		if eng.Test.Tier == "container" && !containerRuntime {
			res.Status = StatusSkip
			res.Reason = "server has no container runtime"
			return res
		}
		for _, req := range eng.Test.Requires {
			if req == "container-runtime" && !containerRuntime {
				res.Status = StatusSkip
				res.Reason = "server has no container runtime"
				return res
			}
			if req == "postgres" || req == "redis" || req == "sqlite" {
				res.Status = StatusSkip
				res.Reason = "requires external dependency: " + req
				return res
			}
		}
	}
	base := opts.NameBase
	if strings.TrimSpace(base) == "" {
		base = "smoke"
	}
	name := fmt.Sprintf("%s-%s-%d", base, engID, time.Now().UnixNano()%1_000_000)
	res.Name = name

	createPath := "/api/services"
	if kind == "addon" {
		createPath = "/api/addons"
	}
	var env addonEnvelope
	_, err := c.do(http.MethodPost, createPath, map[string]any{
		"name": name, "engine": eng.ID, "serverId": serverID,
	}, &env)
	if err != nil {
		res.Status = StatusFail
		res.Reason = "create: " + err.Error()
		return res
	}
	resInfo, ok := env.resource(kind)
	if !ok || resInfo.ID == "" {
		res.Status = StatusFail
		res.Reason = "create response did not include a resource id"
		return res
	}
	res.ResourceID = resInfo.ID
	cleanup := func() error {
		if opts.Keep {
			return nil
		}
		delPath := "/api/services/" + url.PathEscape(res.ResourceID) + "?purge=1"
		if kind == "addon" {
			delPath = "/api/addons/" + url.PathEscape(res.ResourceID) + "?force=1&purge=1"
		}
		_, derr := c.do(http.MethodDelete, delPath, nil, nil)
		return derr
	}
	defer func() {
		if cerr := cleanup(); cerr != nil {
			res.Reason = strings.TrimSpace(res.Reason + "; cleanup: " + cerr.Error())
			if res.Status == StatusPass {
				res.Status = StatusFail
			}
		}
	}()

	// Wait for provisioning.
	getPath := "/api/services/" + url.PathEscape(resInfo.ID)
	if kind == "addon" {
		getPath = "/api/addons/" + url.PathEscape(resInfo.ID)
	}
	deadline := time.Now().Add(opts.Timeout)
	lastStatus := resInfo.Status
	for {
		var cur addonEnvelope
		if _, err := c.do(http.MethodGet, getPath, nil, &cur); err != nil {
			res.Status = StatusFail
			res.Reason = "poll: " + err.Error()
			return res
		}
		info, ok := cur.resource(kind)
		if ok {
			lastStatus = info.Status
			switch info.Status {
			case "running", "active":
				goto provisioned
			case "failed", "crashed":
				res.Status = StatusFail
				res.Reason = fmt.Sprintf("provisioning ended as %s", info.Status)
				if le := cur.lastError(); le != "" {
					res.Reason += ": " + le
				}
				return res
			}
		}
		if time.Now().After(deadline) {
			res.Status = StatusFail
			res.Reason = fmt.Sprintf("timed out waiting for provisioning (last status %q)", lastStatus)
			return res
		}
		time.Sleep(2 * time.Second)
	}
provisioned:

	// Run the verification endpoint.
	verifyPath := getPath + "/verify"
	var vresp struct {
		Result VerifySnapshot `json:"result"`
	}
	if _, err := c.do(http.MethodPost, verifyPath, map[string]any{}, &vresp); err != nil {
		res.Status = StatusFail
		res.Reason = "verify: " + err.Error()
		return res
	}
	res.Verification = vresp.Result
	if vresp.Result.OK {
		res.Status = StatusPass
		return res
	}
	res.Status = StatusFail
	var failed []string
	for _, chk := range vresp.Result.Checks {
		if chk.Status == "fail" {
			failed = append(failed, chk.Name+": "+chk.Detail)
		}
	}
	if len(failed) > 0 {
		res.Reason = strings.Join(failed, "; ")
	} else {
		res.Reason = "verification failed"
	}
	return res
}

// SortDeviceResults orders results by engine ID for stable reports.
func SortDeviceResults(results []DeviceResult) {
	sort.Slice(results, func(i, j int) bool { return results[i].Engine < results[j].Engine })
}
