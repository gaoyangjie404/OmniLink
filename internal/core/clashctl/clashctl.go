// Package clashctl is the Clash external-controller REST client shared
// by the cores that speak it: the embedded mihomo engine and the
// external Concord engine both serve /proxies, /connections and delay
// tests on the profile's external-controller address, guarded by the
// profile secret. Name is the core's display name for error text.
package clashctl

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"gopkg.in/yaml.v3"
)

// Client talks to one running core's controller. It is a snapshot:
// build a fresh one when the address, secret or group order changes.
type Client struct {
	// Name names the core in errors ("mihomo", "Concord").
	Name string
	// HTTP is the transport; nil uses a 10s-timeout default.
	HTTP *http.Client
	// Addr is the external-controller host:port; empty means the core
	// is not running.
	Addr   string
	Secret string
	// GroupOrder is the profile's proxy-group order, so Groups reports
	// the main group first.
	GroupOrder []string
	// MaxDelayProbes bounds parallel delay requests; 0 means 16.
	// Concord caps group delay probing lower than mihomo.
	MaxDelayProbes int
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

// ControllerOf reads external-controller and secret out of a compiled
// Clash config, so Start knows where the controller will listen.
func ControllerOf(config []byte) (addr, secret string, err error) {
	var doc struct {
		ExternalController string `yaml:"external-controller"`
		Secret             string `yaml:"secret"`
	}
	if err := yaml.Unmarshal(config, &doc); err != nil {
		return "", "", fmt.Errorf("clash config: %w", err)
	}
	return doc.ExternalController, doc.Secret, nil
}

// GroupOrderOf reads the proxy-group names, in order, out of a compiled
// Clash config.
func GroupOrderOf(config []byte) []string {
	var doc struct {
		Groups []struct {
			Name string `yaml:"name"`
		} `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal(config, &doc); err != nil {
		return nil
	}
	names := make([]string, 0, len(doc.Groups))
	for _, g := range doc.Groups {
		if g.Name != "" {
			names = append(names, g.Name)
		}
	}
	return names
}

// GroupsOf reads each proxy-group's member names out of a compiled
// Clash config, in config order. The Concord core compares it with the
// live groups to see which members the engine skipped.
func GroupsOf(config []byte) []core.GroupState {
	var doc struct {
		Groups []struct {
			Name    string   `yaml:"name"`
			Type    string   `yaml:"type"`
			Proxies []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal(config, &doc); err != nil {
		return nil
	}
	out := make([]core.GroupState, 0, len(doc.Groups))
	for _, g := range doc.Groups {
		if g.Name == "" {
			continue
		}
		out = append(out, core.GroupState{Name: g.Name, Type: g.Type, Members: g.Proxies})
	}
	return out
}

// API calls the controller and decodes the JSON answer into out.
func (c *Client) API(ctx context.Context, method, path string, body io.Reader, out any) error {
	if c.Addr == "" {
		return core.ErrNotRunning
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+c.Addr+path, body)
	if err != nil {
		return err
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s controller %s %s: %s: %s", c.Name, method, path, resp.Status, strings.TrimSpace(string(data)))
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// Version is GET /version.
func (c *Client) Version() (string, error) {
	var v struct {
		Version string `json:"version"`
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := c.API(ctx, http.MethodGet, "/version", nil, &v); err != nil {
		return "", err
	}
	return v.Version, nil
}

// proxy is one entry of GET /proxies.
type proxy struct {
	Name string   `json:"name"`
	Type string   `json:"type"`
	Now  string   `json:"now"`
	All  []string `json:"all"`
}

// Groups lists the live policy groups, main group first.
func (c *Client) Groups() ([]core.GroupState, error) {
	if c.Addr == "" {
		return nil, core.ErrNotRunning
	}
	var res struct {
		Proxies map[string]proxy `json:"proxies"`
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.API(ctx, http.MethodGet, "/proxies", nil, &res); err != nil {
		return nil, err
	}
	var groups []core.GroupState
	for _, p := range res.Proxies {
		// Both engines add a built-in GLOBAL selector (every proxy);
		// it is not a profile group, and offering it as one makes the
		// app select a group the profile does not have.
		if p.Name == "GLOBAL" {
			continue
		}
		typ := GroupType(p.Type)
		if typ == "" {
			continue
		}
		groups = append(groups, core.GroupState{
			Name: p.Name, Type: typ, Members: p.All, Selected: p.Now, Now: p.Now,
		})
	}
	order := map[string]int{}
	for i, name := range c.GroupOrder {
		order[name] = i
	}
	sort.Slice(groups, func(i, j int) bool {
		oi, iok := order[groups[i].Name]
		oj, jok := order[groups[j].Name]
		if iok && jok {
			return oi < oj
		}
		if iok != jok {
			return iok
		}
		return groups[i].Name < groups[j].Name
	})
	return groups, nil
}

// GroupType maps controller proxy types to Linker's group types; ""
// for a plain node. Concord reports smart groups as "Smart".
func GroupType(t string) string {
	switch strings.ToLower(t) {
	case "selector":
		return "select"
	case "urltest":
		return "url-test"
	case "fallback":
		return "fallback"
	case "loadbalance":
		return "load-balance"
	case "smart":
		return "smart"
	}
	return ""
}

// Select switches a select group to member.
func (c *Client) Select(group, member string) error {
	body, _ := json.Marshal(map[string]string{"name": member})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return c.API(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), strings.NewReader(string(body)), nil)
}

// Test measures latency through each named outbound, in input order.
func (c *Client) Test(ctx context.Context, names []string, testURL string, timeout time.Duration) ([]core.Delay, error) {
	if testURL == "" {
		testURL = "https://www.gstatic.com/generate_204"
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	out := make([]core.Delay, len(names))
	var wg sync.WaitGroup
	var next atomic.Int64
	probes := c.MaxDelayProbes
	if probes <= 0 {
		probes = 16
	}
	for range min(len(names), probes) {
		wg.Go(func() {
			for {
				i := int(next.Add(1) - 1)
				if i >= len(names) {
					return
				}
				if err := ctx.Err(); err != nil {
					out[i] = core.Delay{Name: names[i], Error: err.Error()}
					continue
				}
				out[i] = c.testOne(ctx, names[i], testURL, timeout)
			}
		})
	}
	wg.Wait()
	return out, nil
}

func (c *Client) testOne(ctx context.Context, name, testURL string, timeout time.Duration) core.Delay {
	q := url.Values{"url": {testURL}, "timeout": {strconv.Itoa(int(timeout.Milliseconds()))}}
	if c.Addr == "" {
		return core.Delay{Name: name, Error: core.ErrNotRunning.Error()}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout+5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+c.Addr+"/proxies/"+url.PathEscape(name)+"/delay?"+q.Encode(), nil)
	if err != nil {
		return core.Delay{Name: name, Error: err.Error()}
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	// The shared client's own timeout must not cap a longer delay
	// budget: a slow node legitimately answers after it.
	client := &http.Client{Transport: c.httpClient().Transport, Timeout: timeout + 5*time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return core.Delay{Name: name, Error: err.Error()}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var res struct {
		Delay   int    `json:"delay"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(data, &res)
	if resp.StatusCode/100 != 2 || res.Delay == 0 {
		msg := res.Message
		if msg == "" {
			msg = resp.Status
		}
		return core.Delay{Name: name, Error: msg}
	}
	return core.Delay{Name: name, MS: res.Delay}
}

// Connection is one entry of GET /connections.
type Connection struct {
	ID       string    `json:"id"`
	Upload   int64     `json:"upload"`
	Download int64     `json:"download"`
	Start    time.Time `json:"start"`
	Chains   []string  `json:"chains"`
	Rule     string    `json:"rule"`
	Metadata struct {
		Network         string `json:"network"`
		Host            string `json:"host"`
		DestinationIP   string `json:"destinationIP"`
		DestinationPort string `json:"destinationPort"`
		SourceIP        string `json:"sourceIP"`
		SourcePort      string `json:"sourcePort"`
		Process         string `json:"process"`
		ProcessPath     string `json:"processPath"`
		Type            string `json:"type"`
		InboundName     string `json:"inboundName"`
	} `json:"metadata"`
}

// ConnectionsSnapshot is GET /connections with its traffic totals.
type ConnectionsSnapshot struct {
	DownloadTotal int64        `json:"downloadTotal"`
	UploadTotal   int64        `json:"uploadTotal"`
	Connections   []Connection `json:"connections"`
}

// FetchConnections reads GET /connections once.
func (c *Client) FetchConnections() (*ConnectionsSnapshot, error) {
	var res ConnectionsSnapshot
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.API(ctx, http.MethodGet, "/connections", nil, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Totals returns bytes sent and received since the core started, from
// the /connections totals.
func (c *Client) Totals() (up, down int64, err error) {
	res, err := c.FetchConnections()
	if err != nil {
		return 0, 0, err
	}
	return res.UploadTotal, res.DownloadTotal, nil
}

// Connections lists open connections.
func (c *Client) Connections() ([]core.Connection, error) {
	res, err := c.FetchConnections()
	if err != nil {
		return nil, err
	}
	out := make([]core.Connection, 0, len(res.Connections))
	for _, cn := range res.Connections {
		chain := append([]string(nil), cn.Chains...)
		// The engines list chains node-first; Linker wants group -> node.
		for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
			chain[i], chain[j] = chain[j], chain[i]
		}
		proc := cn.Metadata.ProcessPath
		if proc == "" {
			proc = cn.Metadata.Process
		}
		out = append(out, core.Connection{
			ID: cn.ID, Network: strings.ToLower(cn.Metadata.Network),
			Host: cn.Metadata.Host, DestIP: cn.Metadata.DestinationIP,
			DestPort: cn.Metadata.DestinationPort, SourceIP: cn.Metadata.SourceIP,
			SourcePort: cn.Metadata.SourcePort, Process: proc,
			Inbound: cn.Metadata.InboundName, Rule: cn.Rule, Chain: chain,
			Upload: cn.Upload, Download: cn.Download, Start: cn.Start,
		})
	}
	return out, nil
}

// ConnectionCount counts open connections.
func (c *Client) ConnectionCount() (int, error) {
	res, err := c.FetchConnections()
	if err != nil {
		return 0, err
	}
	return len(res.Connections), nil
}

// CloseConnection closes one connection, or all when id is empty.
func (c *Client) CloseConnection(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	path := "/connections"
	if id != "" {
		path += "/" + url.PathEscape(id)
	}
	return c.API(ctx, http.MethodDelete, path, nil, nil)
}
