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
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/clashctl"
	mihomoConst "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub"
	"github.com/metacubex/mihomo/hub/executor"
	mihomoLog "github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel/statistic"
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
	addr, secret, err = clashctl.ControllerOf(config)
	if err != nil {
		return "", "", fmt.Errorf("mihomo config: %w", err)
	}
	return addr, secret, nil
}

// groupOrderOf reads the proxy-group names, in order, out of a
// compiled config.
func groupOrderOf(config []byte) []string { return clashctl.GroupOrderOf(config) }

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
			ctrl := c.clashClient().Addr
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
//
// The controller protocol lives in core/clashctl, shared with the
// Concord core; these wrappers snapshot this core's controller state.

func (c *Core) clashClient() *clashctl.Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	return &clashctl.Client{Name: "mihomo", HTTP: c.client, Addr: c.ctrl, Secret: c.secret,
		GroupOrder: c.groupOrder, MaxDelayProbes: 32}
}

func (c *Core) apiVersion() (string, error) { return c.clashClient().Version() }

// Groups implements core.Core.
func (c *Core) Groups() ([]core.GroupState, error) {
	c.mu.Lock()
	running, addr := c.running, c.ctrl
	c.mu.Unlock()
	if !running && addr == "" {
		return nil, core.ErrNotRunning
	}
	return c.clashClient().Groups()
}

// Select implements core.Core.
func (c *Core) Select(group, member string) error {
	return c.clashClient().Select(group, member)
}

// Test implements core.Core.
func (c *Core) Test(ctx context.Context, names []string, testURL string, timeout time.Duration) ([]core.Delay, error) {
	return c.clashClient().Test(ctx, names, testURL, timeout)
}

// --- core.Stats ---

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
	return c.clashClient().Totals()
}

// Connections implements core.Stats.
func (c *Core) Connections() ([]core.Connection, error) {
	return c.clashClient().Connections()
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
	return c.clashClient().ConnectionCount()
}

// CloseConnection implements core.Stats.
func (c *Core) CloseConnection(id string) error {
	return c.clashClient().CloseConnection(id)
}

var (
	_ core.Core        = (*Core)(nil)
	_ core.Stats       = (*Core)(nil)
	_ core.ConnCounter = (*Core)(nil)
	_ core.LogSource   = (*Core)(nil)
)
