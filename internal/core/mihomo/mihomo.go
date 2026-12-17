// Package mihomo embeds mihomo (Clash.Meta) as a library, the same way
// core/singbox embeds sing-box: one process, no external binary. The
// compiled YAML config is parsed and applied through mihomo's hub API;
// the external-controller it opens on localhost is how this package
// reads groups, delays and connections back. Aggregate traffic
// statistics are read directly from the running engine.
//
// mihomo keeps process-global state (listeners, tunnel, DNS), so only
// one Core can run at a time in a process; the daemon keeps one
// instance, like it does for sing-box. Geo databases (GEOIP/GEOSITE
// rules) and the profile cache live under <dir>/mihomo and are
// downloaded by mihomo on first start when a config needs them.
package mihomo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chenhg5/linker/internal/core"
	mihomoConst "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
	mihomoLog "github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"gopkg.in/yaml.v3"
)

// Core is the embedded mihomo engine plus its external-controller
// client.
type Core struct {
	// dir is the data directory: mihomo's home (config copy, geo
	// databases, cache) is dir/mihomo.
	dir string
	// client talks to the external controller; tests point it at a
	// fake controller.
	client *http.Client

	mu      sync.Mutex
	running bool
	ctrl    string // external-controller address of the running core
	secret  string
	// groupOrder is the profile's proxy-group order from the running
	// config, so Groups reports the main group first (the app picks
	// the first select group as the location choice).
	groupOrder []string
}

// processMu serializes the process-global mihomo state; owner is the
// Core currently holding it.
var (
	processMu sync.Mutex
	owner     *Core
)

// New returns a mihomo core keeping its files under dir (the daemon's
// home).
func New(dir string) *Core {
	return &Core{dir: dir, client: &http.Client{Timeout: 10 * time.Second}}
}

// Name implements core.Core.
func (c *Core) Name() string { return "mihomo" }

// Version implements core.Core: the embedded mihomo module version.
func (c *Core) Version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/metacubex/mihomo" {
				if dep.Replace != nil {
					return dep.Replace.Version
				}
				return dep.Version
			}
		}
	}
	return ""
}

// workDir is mihomo's home: config copy, geo databases and cache.
func (c *Core) workDir() string {
	if c.dir == "" {
		return filepath.Join(os.TempDir(), "linker-mihomo")
	}
	return filepath.Join(c.dir, "mihomo")
}

func (c *Core) configPath() string { return filepath.Join(c.workDir(), "config.yaml") }

// prepare points mihomo's global home at workDir and stores a copy of
// the config (mode 0600; it holds node credentials) for inspection
// and for mihomo's own relative-path resolution.
func (c *Core) prepare(config []byte) error {
	dir := c.workDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	mihomoConst.SetHomeDir(dir)
	mihomoConst.SetConfig(c.configPath())
	path := c.configPath()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, config, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// controllerOf reads external-controller and secret out of a compiled
// config, so Start knows where the controller will listen.
func controllerOf(config []byte) (addr, secret string, err error) {
	var doc struct {
		ExternalController string `yaml:"external-controller"`
		Secret             string `yaml:"secret"`
	}
	if err := yaml.Unmarshal(config, &doc); err != nil {
		return "", "", fmt.Errorf("mihomo config: %w", err)
	}
	return doc.ExternalController, doc.Secret, nil
}

// groupOrderOf reads the proxy-group names, in order, out of a
// compiled config.
func groupOrderOf(config []byte) []string {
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

// Check implements core.Core: parse the config with mihomo's own
// parser, without applying it. Parsing a config with GEOIP/GEOSITE
// rules may download the geo databases into the work dir, exactly as
// the first start would.
func (c *Core) Check(config []byte) error {
	processMu.Lock()
	defer processMu.Unlock()
	if err := c.prepare(config); err != nil {
		return err
	}
	if _, err := executor.ParseWithBytes(config); err != nil {
		return fmt.Errorf("mihomo rejected the config: %w", err)
	}
	return nil
}

// Start implements core.Core. Starting a running core replaces its
// config in place (hub.ApplyConfig with force, so listeners and TUN
// are recreated).
func (c *Core) Start(config []byte) error {
	addr, secret, err := controllerOf(config)
	if err != nil {
		return err
	}
	if addr == "" {
		return errors.New("mihomo config has no external-controller; Linker cannot drive it")
	}
	processMu.Lock()
	defer processMu.Unlock()
	if owner != nil && owner != c {
		return errors.New("another embedded mihomo core is already running in this process")
	}
	if err := c.prepare(config); err != nil {
		return err
	}
	cfg, err := executor.ParseWithBytes(config)
	if err != nil {
		return fmt.Errorf("mihomo rejected the config: %w", err)
	}
	groupOrder := groupOrderOf(config)
	c.mu.Lock()
	c.ctrl, c.secret = addr, secret
	c.groupOrder = groupOrder
	c.mu.Unlock()
	hub.ApplyConfig(cfg)
	c.mu.Lock()
	c.running = true
	c.mu.Unlock()
	owner = c
	if err := c.waitReady(15 * time.Second); err != nil {
		c.stopLocked()
		return err
	}
	return nil
}

// waitReady polls the controller until it answers.
func (c *Core) waitReady(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if _, err := c.apiVersion(); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			ctrl := c.controller().addr
			return fmt.Errorf("mihomo did not answer its controller at %s within %s (see the core log)", ctrl, timeout)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Stop implements core.Core: applying an empty config closes the
// listeners, TUN and controller; executor.Shutdown releases the rest.
// Stopping a stopped core is a no-op.
func (c *Core) Stop() error {
	processMu.Lock()
	defer processMu.Unlock()
	c.stopLocked()
	return nil
}

// stopLocked stops the engine. Callers hold processMu.
func (c *Core) stopLocked() {
	c.mu.Lock()
	wasRunning := c.running
	c.running = false
	c.ctrl, c.secret = "", ""
	c.mu.Unlock()
	if owner == c {
		owner = nil
	}
	if !wasRunning {
		return
	}
	if cfg, err := executor.ParseWithBytes([]byte("mode: rule\nlog-level: warning\n")); err == nil {
		hub.ApplyConfig(cfg)
	}
	executor.Shutdown()
}

// Running implements core.Core.
func (c *Core) Running() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running
}

// SetLogSink implements core.LogSource. The first sink subscribes to
// mihomo's process-global log stream for the life of the process;
// lines are forwarded only while a sink is set. Note the stream also
// carries lines mihomo logs while stopped (there are none in
// practice) and is shared if the core is recreated.
func (c *Core) SetLogSink(sink func(core.LogLine)) {
	processLogSink.Lock()
	processLogSink.fn = sink
	processLogSink.Unlock()
	logOnce.Do(func() {
		sub := mihomoLog.Subscribe()
		go func() {
			for ev := range sub {
				processLogSink.RLock()
				s := processLogSink.fn
				processLogSink.RUnlock()
				if s != nil {
					s(core.LogLine{Time: time.Now(), Level: logLevel(ev.LogLevel), Text: ev.Payload})
				}
			}
		}()
	})
}

var logOnce sync.Once
var processLogSink struct {
	sync.RWMutex
	fn func(core.LogLine)
}

func logLevel(l mihomoLog.LogLevel) string {
	switch l {
	case mihomoLog.DEBUG:
		return "debug"
	case mihomoLog.WARNING:
		return "warn"
	case mihomoLog.ERROR:
		return "error"
	case mihomoLog.SILENT:
		return "info"
	default:
		return "info"
	}
}

// MixedPortListening reports whether something accepts on addr; the
// daemon does not use it, tests do.
func MixedPortListening(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// --- external-controller client ---

// controllerState is a snapshot; groupOrder is replaced, never mutated.
type controllerState struct {
	addr, secret string
	running      bool
	groupOrder   []string
}

func (c *Core) controller() controllerState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return controllerState{addr: c.ctrl, secret: c.secret, running: c.running, groupOrder: c.groupOrder}
}

func (c *Core) api(ctx context.Context, ctrl controllerState, method, path string, body io.Reader, out any) error {
	if ctrl.addr == "" {
		return core.ErrNotRunning
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+ctrl.addr+path, body)
	if err != nil {
		return err
	}
	if ctrl.secret != "" {
		req.Header.Set("Authorization", "Bearer "+ctrl.secret)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("mihomo controller %s %s: %s: %s", method, path, resp.Status, strings.TrimSpace(string(data)))
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *Core) apiVersion() (string, error) {
	var v struct {
		Version string `json:"version"`
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := c.api(ctx, c.controller(), http.MethodGet, "/version", nil, &v); err != nil {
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

// Groups implements core.Core.
func (c *Core) Groups() ([]core.GroupState, error) {
	ctrl := c.controller()
	if !ctrl.running && ctrl.addr == "" {
		return nil, core.ErrNotRunning
	}
	var res struct {
		Proxies map[string]proxy `json:"proxies"`
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.api(ctx, ctrl, http.MethodGet, "/proxies", nil, &res); err != nil {
		return nil, err
	}
	var groups []core.GroupState
	for _, p := range res.Proxies {
		// mihomo always adds its built-in GLOBAL selector (every
		// proxy); it is not a profile group, and offering it as one
		// makes the app select a group the profile does not have.
		if p.Name == "GLOBAL" {
			continue
		}
		typ := groupType(p.Type)
		if typ == "" {
			continue
		}
		groups = append(groups, core.GroupState{
			Name: p.Name, Type: typ, Members: p.All, Selected: p.Now, Now: p.Now,
		})
	}
	order := map[string]int{}
	for i, name := range ctrl.groupOrder {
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

// groupType maps mihomo proxy types to Linker's group types; "" for a
// plain node.
func groupType(t string) string {
	switch strings.ToLower(t) {
	case "selector":
		return "select"
	case "urltest":
		return "url-test"
	case "fallback":
		return "fallback"
	case "loadbalance":
		return "load-balance"
	}
	return ""
}

// Select implements core.Core.
func (c *Core) Select(group, member string) error {
	body, _ := json.Marshal(map[string]string{"name": member})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return c.api(ctx, c.controller(), http.MethodPut, "/proxies/"+url.PathEscape(group), strings.NewReader(string(body)), nil)
}

// maxDelayProbes bounds parallel controller requests in each test batch.
const maxDelayProbes = 32

// Test implements core.Core. Workers write results in input order.
func (c *Core) Test(ctx context.Context, names []string, testURL string, timeout time.Duration) ([]core.Delay, error) {
	if testURL == "" {
		testURL = "https://www.gstatic.com/generate_204"
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	out := make([]core.Delay, len(names))
	var wg sync.WaitGroup
	ctrl := c.controller()
	var next atomic.Int64
	for range min(len(names), maxDelayProbes) {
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
				out[i] = c.testOne(ctx, ctrl, names[i], testURL, timeout)
			}
		})
	}
	wg.Wait()
	return out, nil
}

func (c *Core) testOne(ctx context.Context, ctrl controllerState, name, testURL string, timeout time.Duration) core.Delay {
	q := url.Values{"url": {testURL}, "timeout": {strconv.Itoa(int(timeout.Milliseconds()))}}
	if ctrl.addr == "" {
		return core.Delay{Name: name, Error: core.ErrNotRunning.Error()}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout+5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+ctrl.addr+"/proxies/"+url.PathEscape(name)+"/delay?"+q.Encode(), nil)
	if err != nil {
		return core.Delay{Name: name, Error: err.Error()}
	}
	if ctrl.secret != "" {
		req.Header.Set("Authorization", "Bearer "+ctrl.secret)
	}
	resp, err := c.client.Do(req)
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

// --- core.Stats ---

type connection struct {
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

type connections struct {
	DownloadTotal int64        `json:"downloadTotal"`
	UploadTotal   int64        `json:"uploadTotal"`
	Connections   []connection `json:"connections"`
}

func (c *Core) fetchConnections() (*connections, error) {
	var res connections
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.api(ctx, c.controller(), http.MethodGet, "/connections", nil, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Totals implements core.Stats.
func (c *Core) Totals() (up, down int64, err error) {
	// Read only the two atomic counters: Snapshot would still allocate
	// per-connection data. A fake HTTP controller never marks c.running.
	c.mu.Lock()
	if c.running {
		up, down = statistic.DefaultManager.Total()
		c.mu.Unlock()
		return up, down, nil
	}
	c.mu.Unlock()
	res, err := c.fetchConnections()
	if err != nil {
		return 0, 0, err
	}
	return res.UploadTotal, res.DownloadTotal, nil
}

// Connections implements core.Stats.
func (c *Core) Connections() ([]core.Connection, error) {
	res, err := c.fetchConnections()
	if err != nil {
		return nil, err
	}
	out := make([]core.Connection, 0, len(res.Connections))
	for _, cn := range res.Connections {
		chain := append([]string(nil), cn.Chains...)
		// mihomo lists chains node-first; Linker wants group -> node.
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

// ConnectionCount implements core.ConnCounter.
func (c *Core) ConnectionCount() (int, error) {
	c.mu.Lock()
	if c.running {
		n := 0
		statistic.DefaultManager.Range(func(statistic.Tracker) bool {
			n++
			return true
		})
		c.mu.Unlock()
		return n, nil
	}
	c.mu.Unlock()
	res, err := c.fetchConnections()
	if err != nil {
		return 0, err
	}
	return len(res.Connections), nil
}

// CloseConnection implements core.Stats.
func (c *Core) CloseConnection(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	path := "/connections"
	if id != "" {
		path += "/" + url.PathEscape(id)
	}
	return c.api(ctx, c.controller(), http.MethodDelete, path, nil, nil)
}

var (
	_ core.Core        = (*Core)(nil)
	_ core.Stats       = (*Core)(nil)
	_ core.ConnCounter = (*Core)(nil)
	_ core.LogSource   = (*Core)(nil)
)
