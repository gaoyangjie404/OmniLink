// Package concord adapts the independently installed Concord engine
// (concord-net/concord), the experimental fourth core. Like Xray it
// runs as an ordinary-user external process beside the app
// (concord-engine[.exe]); unlike Xray it reads the same Clash YAML
// profile as mihomo and serves the same external-controller REST API,
// so groups, delays and connections come from core/clashctl.
//
// The trial core is system-proxy only: it never creates a TUN device
// and refuses configs that ask for one (or for Concord's MITM module
// support), so the unsigned engine never needs administrator rights.
package concord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/clashctl"
	"github.com/chenhg5/linker/internal/core/remote"
	"gopkg.in/yaml.v3"
)

// PinnedVersion is the Concord release the package ships and
// scripts/install-concord-engine.py installs. The engine is not
// auto-updated; a new pin is a deliberate OmniLink change.
const PinnedVersion = "v0.1.0+3"

// startupTimeout bounds waiting for the controller. A first start may
// download the geo databases (geoip.metadb, GeoSite.dat) before the
// controller answers, which took seconds on a fast link in testing;
// the bundled resources/concord copies normally prevent that.
const startupTimeout = 60 * time.Second

type Core struct {
	home, executable string
	// client talks to the external controller; tests point it at a
	// fake controller.
	client *http.Client

	life sync.Mutex // check/start/stop serialize subprocess ownership
	mu   sync.Mutex
	cmd  *exec.Cmd
	done chan struct{}
	// stopping is closed by stopLocked so the exit watcher does not
	// report a deliberate stop as a crash.
	stopping   chan struct{}
	ctrl       string
	secret     string
	groupOrder []string
	// warnings is the latest Check/Start caveat set (core.Warner).
	warnings []string
	// lastConfig is the config of the last successful start, restored
	// when a reload fails, as the Xray adapter does.
	lastConfig []byte
	sink       func(core.LogLine)
	version    string
}

// New returns a Concord core keeping its files under home/concord and
// running the engine at executable (absolute, beside the app).
func New(home, executable string) *Core {
	return &Core{home: home, executable: executable, client: &http.Client{Timeout: 10 * time.Second}}
}

// Name implements core.Core.
func (*Core) Name() string { return "concord" }

// Available reports whether the engine can run here, without starting
// anything. The daemon shows the reason in the core list.
func (c *Core) Available() error {
	if !remote.OrdinaryWorkerAllowed() {
		return errors.New("Concord can only run as a non-elevated desktop user")
	}
	if !filepath.IsAbs(c.executable) {
		return errors.New("Concord needs an absolute executable path from the application")
	}
	if fi, err := os.Stat(c.executable); err != nil || !fi.Mode().IsRegular() || !executableFile(fi) {
		return fmt.Errorf("Concord engine is missing; keep %s beside OmniLink and use the complete package", filepath.Base(c.executable))
	}
	return nil
}

var versionPattern = regexp.MustCompile(`(?m)^v?([0-9]+\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9.-]+)?)\s*$`)

// Version implements core.Core. Concord v0.1.0+3 has no --version
// flag (it arrived in v0.1.1); the running controller's /version is
// authoritative, then a --version probe for newer engines, then the
// pinned release this build ships.
func (c *Core) Version() string {
	if c.Running() {
		if v, err := c.clashClient().Version(); err == nil && v != "" {
			return v
		}
	}
	c.mu.Lock()
	version := c.version
	c.mu.Unlock()
	if version != "" {
		return version
	}
	if c.Available() != nil {
		return ""
	}
	version = PinnedVersion
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := c.command(ctx, "--version")
	cmd.Stdin = bytes.NewReader(nil) // never wait on the IPC token line
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err == nil {
		if m := versionPattern.FindSubmatch(out.Bytes()); len(m) == 2 {
			version = "v" + string(m[1])
		}
	}
	c.mu.Lock()
	c.version = version
	c.mu.Unlock()
	return version
}

// Warnings implements core.Warner.
func (c *Core) Warnings() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.warnings)
}

func (c *Core) setWarnings(w []string) {
	c.mu.Lock()
	c.warnings = w
	c.mu.Unlock()
}

// SetLogSink implements core.LogSource.
func (c *Core) SetLogSink(sink func(core.LogLine)) {
	c.mu.Lock()
	c.sink = sink
	c.mu.Unlock()
}

func (c *Core) log(level, message string) {
	c.mu.Lock()
	sink := c.sink
	c.mu.Unlock()
	if sink != nil {
		sink(core.LogLine{Time: time.Now(), Level: level, Text: message})
	}
}

// workDir is Concord's home: the config copy, geo databases and
// provider caches live under home/concord.
func (c *Core) workDir() string {
	if c.home == "" {
		return filepath.Join(os.TempDir(), "linker-concord")
	}
	return filepath.Join(c.home, "concord")
}

func (c *Core) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.executable, args...)
	prepareProcess(cmd)
	cmd.Env = sanitizedProcessEnv()
	// Never return the engine's raw output to the daemon: it can carry
	// node names and subscription details. Callers that need stdout
	// (the -t JSON, --version) set it themselves.
	cmd.Stderr = io.Discard
	cmd.Stdout = io.Discard
	return cmd
}

func sanitizedProcessEnv() []string {
	in := os.Environ()
	out := make([]string, 0, len(in))
	for _, line := range in {
		key, _, _ := strings.Cut(line, "=")
		if strings.HasPrefix(strings.ToUpper(key), "CONCORD_") {
			continue
		}
		out = append(out, line)
	}
	return out
}

// checkReport is `concord -t` output: structured warnings when the
// profile loads, or one error when it does not.
type checkReport struct {
	Warnings []struct {
		Level   string `json:"level"`
		Code    string `json:"code"`
		Path    string `json:"path"`
		Message string `json:"message"`
		Subject *struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		} `json:"subject"`
	} `json:"warnings"`
	Error string `json:"error"`
}

var anyURL = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://\S+`)

// cleanEngineText makes an engine message safe to show: URLs (which
// can carry tokens) are masked and the text is capped. Node names
// stay; the person needs them to know what was skipped.
func cleanEngineText(s string) string {
	s = anyURL.ReplaceAllString(s, "***")
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

// guardSections refuses config sections the trial core must not run:
// a TUN device (needs administrator rights for the unsigned engine)
// and MITM interception (a security surface OmniLink does not offer).
// The compiler never emits either; a raw Merge/Script override can.
func guardSections(config []byte) error {
	var doc struct {
		TUN *struct {
			Enable bool `yaml:"enable"`
		} `yaml:"tun"`
		MITM *struct {
			Enable bool `yaml:"enable"`
		} `yaml:"mitm"`
	}
	if err := yaml.Unmarshal(config, &doc); err != nil {
		return fmt.Errorf("Concord config: %w", err)
	}
	if doc.TUN != nil && doc.TUN.Enable {
		return errors.New("enhanced mode (TUN) is not available with the Concord core yet; turn it off or choose another core")
	}
	if doc.MITM != nil && doc.MITM.Enable {
		return errors.New("the Concord core's MITM interception is not enabled in OmniLink; remove the mitm section from the override")
	}
	return nil
}

// Check implements core.Core: `concord -t` loads the profile without
// running it. Nodes Concord does not support are skipped with
// warnings, not a failed check; they are kept for core.Warner.
func (c *Core) Check(config []byte) error {
	c.life.Lock()
	defer c.life.Unlock()
	return c.check(config)
}

func (c *Core) check(config []byte) error {
	if err := c.Available(); err != nil {
		return err
	}
	if err := guardSections(config); err != nil {
		return err
	}
	dir := c.workDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, "check.yaml")
	if err := writeConfigFile(path, config); err != nil {
		return err
	}
	defer os.Remove(path)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := c.command(ctx, "-t", "-c", path)
	cmd.Stdin = bytes.NewReader(nil)
	var out bytes.Buffer
	cmd.Stdout = &out
	runErr := cmd.Run()
	var report checkReport
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &report); err != nil {
		c.log("warn", "Concord config check produced no readable report (engine output not logged)")
		if ctx.Err() != nil {
			return errors.New("Concord configuration validation timed out")
		}
		return errors.New("Concord rejected its generated configuration; verify that the engine is installed")
	}
	if report.Error != "" {
		return fmt.Errorf("Concord rejected the config: %s", cleanEngineText(report.Error))
	}
	if runErr != nil {
		return errors.New("Concord rejected its generated configuration; verify that the engine is installed")
	}
	var warnings []string
	for _, w := range report.Warnings {
		if w.Level != "warning" || w.Message == "" {
			continue
		}
		msg := "Concord: " + cleanEngineText(w.Message)
		if !slices.Contains(warnings, msg) {
			warnings = append(warnings, msg)
		}
	}
	c.setWarnings(warnings)
	return nil
}

// writeConfigFile writes a config holding node credentials, mode 0600,
// atomically.
func writeConfigFile(path string, config []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, config, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// seedGeo copies bundled geo databases (resources/concord beside the
// engine) into the work dir when missing, so a first start with
// GEOIP/GEOSITE rules does not wait on a download. Existing files are
// never replaced; Concord downloads what is still missing itself.
func (c *Core) seedGeo() {
	src := filepath.Join(filepath.Dir(c.executable), "resources", "concord")
	for _, name := range []string{"geoip.metadb", "GeoSite.dat", "ASN.mmdb"} {
		dest := filepath.Join(c.workDir(), name)
		if _, err := os.Stat(dest); err == nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil || len(data) == 0 {
			continue
		}
		tmp := dest + ".tmp"
		if os.WriteFile(tmp, data, 0o644) == nil {
			_ = os.Rename(tmp, dest)
		}
	}
}

// Running implements core.Core.
func (c *Core) Running() bool {
	c.mu.Lock()
	done := c.done
	c.mu.Unlock()
	if done == nil {
		return false
	}
	select {
	case <-done:
		return false
	default:
		return true
	}
}

// ProcessPID implements core.Processer: the engine process's pid while
// it runs, 0 while it does not.
func (c *Core) ProcessPID() int {
	c.mu.Lock()
	cmd, done := c.cmd, c.done
	c.mu.Unlock()
	if cmd == nil || cmd.Process == nil || done == nil {
		return 0
	}
	select {
	case <-done:
		return 0
	default:
		return cmd.Process.Pid
	}
}

// Start implements core.Core. Starting a running core replaces its
// config; a failed reload restores the previous one.
func (c *Core) Start(config []byte) error {
	c.life.Lock()
	defer c.life.Unlock()
	config = slices.Clone(config)
	if err := c.check(config); err != nil {
		return err // do not disturb a running instance
	}
	wasRunning := c.Running()
	c.stopLocked()
	if err := c.start(config); err == nil {
		c.mu.Lock()
		c.lastConfig = config
		c.mu.Unlock()
		c.log("info", "Concord proxy started ("+PinnedVersion+" engine, system proxy mode)")
		return nil
	} else if wasRunning {
		c.mu.Lock()
		prev := c.lastConfig
		c.mu.Unlock()
		if prev != nil && c.start(prev) == nil {
			c.log("warn", "Concord reload failed; restored the previous Concord configuration")
			return fmt.Errorf("Concord reload failed; previous Concord configuration restored: %w", err)
		}
		c.log("error", "Concord reload failed and the previous configuration could not be restored")
		return err
	} else {
		return err
	}
}

func (c *Core) start(config []byte) error {
	addr, secret, err := clashctl.ControllerOf(config)
	if err != nil {
		return err
	}
	if addr == "" {
		return errors.New("Concord config has no external-controller; OmniLink cannot drive it")
	}
	dir := c.workDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	c.seedGeo()
	path := filepath.Join(dir, "config.yaml")
	if err := writeConfigFile(path, config); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := c.command(ctx, "run", "-c", path, "-d", dir)
	cmd.Stdin = bytes.NewReader(nil)
	diagnostics := &redactedDiagnostics{emit: c.log}
	cmd.Stdout, cmd.Stderr = diagnostics, diagnostics
	if err := cmd.Start(); err != nil {
		cancel()
		return errors.New("could not execute the installed Concord engine")
	}
	releaseGuard, guardErr := guardProcess(cmd)
	if guardErr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		cancel()
		return errors.New("could not isolate the lifetime of the Concord process")
	}
	done := make(chan struct{})
	stopping := make(chan struct{})
	c.mu.Lock()
	c.cmd, c.done, c.stopping = cmd, done, stopping
	c.ctrl, c.secret = addr, secret
	c.groupOrder = clashctl.GroupOrderOf(config)
	c.mu.Unlock()
	go func() {
		_ = cmd.Wait()
		releaseGuard()
		cancel()
		close(done)
		select {
		case <-stopping:
		default:
			c.log("error", "Concord engine exited; its proxy listeners are closed")
		}
	}()
	if err := c.waitReady(done); err != nil {
		c.stopLocked()
		return err
	}
	if err := c.verifyGroups(config); err != nil {
		c.stopLocked()
		return err
	}
	return nil
}

// waitReady polls the controller until it answers or the engine exits.
func (c *Core) waitReady(done chan struct{}) error {
	deadline := time.Now().Add(startupTimeout)
	for {
		if _, err := c.clashClient().Version(); err == nil {
			return nil
		}
		select {
		case <-done:
			return errors.New("Concord engine exited before its controller answered (see the core log)")
		default:
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("Concord did not answer its controller at %s within %s (see the core log)", c.clashClient().Addr, startupTimeout)
		}
		time.Sleep(150 * time.Millisecond)
	}
}

// verifyGroups compares the config's groups with the live ones.
// Concord skips nodes it does not support (some only at runtime, not
// in `concord -t`), dropping them from their groups: a group left
// empty fails the start so the daemon rolls back instead of routing
// into nothing, and dropped members join the warnings.
func (c *Core) verifyGroups(config []byte) error {
	want := clashctl.GroupsOf(config)
	if len(want) == 0 {
		return nil
	}
	live, err := c.clashClient().Groups()
	if err != nil {
		return fmt.Errorf("Concord controller did not list its groups: %w", err)
	}
	byName := map[string]core.GroupState{}
	for _, g := range live {
		byName[g.Name] = g
	}
	warnings := c.Warnings()
	for _, g := range want {
		liveGroup, ok := byName[g.Name]
		if !ok || len(liveGroup.Members) == 0 {
			if len(g.Members) > 0 {
				return fmt.Errorf("Concord skipped every member of group %q (unsupported nodes); the previous core stays in charge", g.Name)
			}
			continue
		}
		for _, member := range g.Members {
			if slices.Contains(liveGroup.Members, member) {
				continue
			}
			msg := fmt.Sprintf("Concord: node %q was skipped by the Concord core and dropped from group %q", member, g.Name)
			// The -t report may already name the node; do not repeat it.
			mentioned := false
			for _, w := range warnings {
				if strings.Contains(w, member) {
					mentioned = true
					break
				}
			}
			if !mentioned && !slices.Contains(warnings, msg) {
				warnings = append(warnings, msg)
			}
		}
	}
	c.setWarnings(warnings)
	return nil
}

// Stop implements core.Core. Stopping a stopped core is a no-op.
func (c *Core) Stop() error {
	c.life.Lock()
	defer c.life.Unlock()
	wasRunning := c.Running()
	c.stopLocked()
	if wasRunning {
		c.log("info", "Concord proxy stopped")
	}
	return nil
}

// stopLocked terminates the engine and waits for it. Callers hold life.
func (c *Core) stopLocked() {
	c.mu.Lock()
	cmd, done, stopping := c.cmd, c.done, c.stopping
	c.cmd, c.done, c.stopping = nil, nil, nil
	c.ctrl, c.secret = "", ""
	c.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	close(stopping)
	terminateProcess(cmd)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
}

func (c *Core) clashClient() *clashctl.Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	return &clashctl.Client{Name: "Concord", HTTP: c.client, Addr: c.ctrl, Secret: c.secret,
		GroupOrder: c.groupOrder, MaxDelayProbes: 10}
}

// Groups implements core.Core.
func (c *Core) Groups() ([]core.GroupState, error) {
	if !c.Running() {
		return nil, core.ErrNotRunning
	}
	return c.clashClient().Groups()
}

// Select implements core.Core.
func (c *Core) Select(group, member string) error {
	if !c.Running() {
		return core.ErrNotRunning
	}
	return c.clashClient().Select(group, member)
}

// Test implements core.Core.
func (c *Core) Test(ctx context.Context, names []string, url string, timeout time.Duration) ([]core.Delay, error) {
	return c.clashClient().Test(ctx, names, url, timeout)
}

// Totals implements core.Stats, from the controller's /connections
// totals.
func (c *Core) Totals() (int64, int64, error) {
	if !c.Running() {
		return 0, 0, core.ErrNotRunning
	}
	return c.clashClient().Totals()
}

// Connections implements core.Stats.
func (c *Core) Connections() ([]core.Connection, error) {
	if !c.Running() {
		return nil, core.ErrNotRunning
	}
	return c.clashClient().Connections()
}

// ConnectionCount implements core.ConnCounter.
func (c *Core) ConnectionCount() (int, error) {
	if !c.Running() {
		return 0, core.ErrNotRunning
	}
	return c.clashClient().ConnectionCount()
}

// CloseConnection implements core.Stats.
func (c *Core) CloseConnection(id string) error {
	if !c.Running() {
		return core.ErrNotRunning
	}
	return c.clashClient().CloseConnection(id)
}

var (
	_ core.Core        = (*Core)(nil)
	_ core.Stats       = (*Core)(nil)
	_ core.ConnCounter = (*Core)(nil)
	_ core.LogSource   = (*Core)(nil)
	_ core.Warner      = (*Core)(nil)
)
