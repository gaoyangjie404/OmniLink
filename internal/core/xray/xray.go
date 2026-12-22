// Package xray adapts the independently installed Xray-core executable.
// It never links Xray's dependencies into OmniLink or opens a public API.
package xray

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/remote"
	"google.golang.org/grpc"
)

const startupTimeout = 10 * time.Second

type Core struct {
	home, executable string
	systemTUN        bool
	life             sync.Mutex // check/start/stop serialize subprocess ownership
	mu               sync.RWMutex
	live             *instance
	sink             func(core.LogLine)
	version          string
}

func New(home, executable string) *Core {
	return &Core{home: home, executable: executable}
}
func (*Core) Name() string { return "xray" }

func (c *Core) Available() error {
	if c.systemTUN {
		return c.systemAvailable()
	}
	if !remote.OrdinaryWorkerAllowed() {
		return errors.New("Xray can only run as a non-elevated desktop user")
	}
	if !filepath.IsAbs(c.executable) {
		return errors.New("Xray needs an absolute executable path from the application")
	}
	if fi, err := os.Stat(c.executable); err != nil || !fi.Mode().IsRegular() || !executableFile(fi) {
		return errors.New("Xray executable is missing or not executable")
	}
	return nil
}

var versionPattern = regexp.MustCompile(`(?m)^Xray ([0-9]+\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9.-]+)?)\b`)

func (c *Core) Version() string {
	c.mu.RLock()
	version := c.version
	c.mu.RUnlock()
	if version != "" || c.Available() != nil {
		return version
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := c.command(ctx, "version")
	cmd.Stdout = nil
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	m := versionPattern.FindSubmatch(out)
	if len(m) != 2 {
		return ""
	}
	version = string(m[1])
	c.mu.Lock()
	c.version = version
	c.mu.Unlock()
	return version
}

func (c *Core) SetLogSink(sink func(core.LogLine)) {
	c.mu.Lock()
	c.sink = sink
	c.mu.Unlock()
}

func (c *Core) log(level, message string) {
	c.mu.RLock()
	sink := c.sink
	c.mu.RUnlock()
	if sink != nil {
		sink(core.LogLine{Time: time.Now(), Level: level, Text: message})
	}
}

func (c *Core) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.executable, args...)
	if c.systemTUN {
		prepareSystemProcess(cmd, c.home)
	} else {
		prepareProcess(cmd)
		cmd.Env = sanitizedProcessEnv(c.executable)
	}
	// Never return the engine's stdout/stderr or raw configuration errors
	// to the daemon: they may include a URL, UUID, password or client data.
	cmd.Stderr = io.Discard
	cmd.Stdout = io.Discard
	return cmd
}

func sanitizedProcessEnv(executable string) []string {
	in := os.Environ()
	out := make([]string, 0, len(in)+1)
	for _, line := range in {
		key, _, _ := strings.Cut(line, "=")
		// Prevent inherited profile-time overrides of asset or config
		// paths. Other inherited application environment remains intact.
		upper := strings.ToUpper(key)
		if strings.HasPrefix(upper, "XRAY_") || strings.HasPrefix(upper, "XRAY.") ||
			strings.HasPrefix(upper, "V2RAY_") || strings.HasPrefix(upper, "V2RAY.") {
			continue
		}
		out = append(out, line)
	}
	root := filepath.Dir(executable)
	bundled := filepath.Join(root, "resources", "xray")
	if info, err := os.Stat(bundled); err == nil && info.IsDir() {
		out = append(out, "XRAY_LOCATION_ASSET="+bundled)
	} else {
		out = append(out, "XRAY_LOCATION_ASSET="+root)
	}
	return out
}

func (c *Core) Check(b []byte) error {
	c.life.Lock()
	defer c.life.Unlock()
	return c.check(b)
}

func (c *Core) check(b []byte) error {
	if err := c.Available(); err != nil {
		return err
	}
	doc, err := readConfigMode(b, c.systemTUN)
	if err != nil {
		return err
	}
	cfg, _, err := doc.engineConfig(nil, 1)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()
	cmd := c.command(ctx, "run", "-test", "-config", "stdin:")
	cmd.Stdin = bytes.NewReader(cfg)
	if err := cmd.Run(); err != nil {
		c.log("warn", "Xray rejected its generated configuration (engine output not logged)")
		if ctx.Err() != nil {
			return errors.New("Xray configuration validation timed out")
		}
		return errors.New("Xray rejected its generated configuration; verify that the engine and required Xray Geo assets are installed")
	}
	return nil
}

type instance struct {
	ctx        context.Context
	cancel     context.CancelFunc
	id         string
	config     []byte
	listeners  []net.Listener
	cmd        *exec.Cmd
	done       chan struct{}
	manage     *grpc.ClientConn
	probeAddr  string
	auth       probeAuth
	groupsMu   sync.RWMutex
	groups     []core.GroupState
	tags       map[string]string
	auto       bool
	probeSlots chan struct{}
	stopping   chan struct{}
	metrics
}

func newInstance() *instance {
	ctx, cancel := context.WithCancel(context.Background())
	return &instance{ctx: ctx, cancel: cancel, id: core.NewLogBoot(), done: make(chan struct{}),
		stopping: make(chan struct{}), probeSlots: make(chan struct{}, probeWorkers), metrics: metrics{active: make(map[string]*trackedConn)}}
}

func (c *Core) current() *instance {
	c.mu.RLock()
	s := c.live
	c.mu.RUnlock()
	if s == nil {
		return nil
	}
	select {
	case <-s.done:
		return nil
	default:
		return s
	}
}

func (c *Core) Running() bool { return c.current() != nil }

// ProcessPID implements core.Processer: the engine process's pid while
// it runs, 0 while it does not.
func (c *Core) ProcessPID() int {
	s := c.current()
	if s == nil || s.cmd == nil || s.cmd.Process == nil {
		return 0
	}
	return s.cmd.Process.Pid
}

func (c *Core) setInstance(s *instance) {
	c.mu.Lock()
	c.live = s
	c.mu.Unlock()
}

func (c *Core) Start(config []byte) error {
	c.life.Lock()
	defer c.life.Unlock()
	config = slices.Clone(config)
	if err := c.check(config); err != nil {
		return err // do not disturb a running instance
	}
	old := c.current()
	c.stop()
	s, err := c.start(config, nil)
	if err == nil {
		c.setInstance(s)
		c.log("info", "Xray proxy started")
		return nil
	}
	if old != nil {
		old.groupsMu.RLock()
		groups := slices.Clone(old.groups)
		old.groupsMu.RUnlock()
		previous, restoreErr := c.start(old.config, groups)
		if restoreErr == nil {
			c.setInstance(previous)
			c.log("warn", "Xray reload failed; restored the previous Xray configuration")
			return fmt.Errorf("Xray reload failed; previous Xray configuration restored: %w", err)
		}
		c.log("error", "Xray reload failed and the previous configuration could not be restored")
		return fmt.Errorf("Xray reload failed (%v); restarting its previous configuration failed: %w", err, restoreErr)
	}
	return err
}

func (c *Core) start(config []byte, restore []core.GroupState) (_ *instance, err error) {
	if c.systemTUN {
		if err := c.Available(); err != nil {
			return nil, err
		}
	}
	d, err := readConfigMode(config, c.systemTUN)
	if err != nil {
		return nil, err
	}
	if d.tun {
		if _, err := net.InterfaceByName(systemTUNName); err == nil {
			return nil, errors.New("the Xray TUN interface already exists")
		}
	}
	s := newInstance()
	s.config, s.groups, s.tags = config, d.meta.Groups, d.meta.Tags
	for _, g := range s.groups {
		if g.Type == "url-test" || g.Type == "fallback" || g.Type == "load-balance" {
			s.auto = true
		}
	}
	defer func() {
		if err != nil {
			s.stop()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()
	for _, listener := range d.listeners {
		l, bindErr := (&net.ListenConfig{}).Listen(ctx, "tcp", listener.address())
		if bindErr != nil {
			return nil, fmt.Errorf("could not bind Xray proxy listener %s", listener.address())
		}
		s.listeners = append(s.listeners, l)
	}
	// Hold ephemeral allocations until just before starting the subprocess
	// so duplicate reservations cannot be made for listeners in this plan.
	reservations := []net.Listener{}
	defer func() {
		for _, r := range reservations {
			_ = r.Close()
		}
	}()
	backends := make([]int, len(s.listeners))
	for i := range backends {
		l, p, err := reservePort()
		if err != nil {
			return nil, errors.New("could not allocate an internal Xray listener")
		}
		reservations = append(reservations, l)
		backends[i] = p
	}
	l, p, err := reservePort()
	if err != nil {
		return nil, errors.New("could not allocate the private Xray control listener")
	}
	reservations = append(reservations, l)
	s.probeAddr = loopback(p)
	b, auth, err := d.engineConfig(backends, p)
	if err != nil {
		return nil, err
	}
	s.auth = auth
	for _, l := range reservations {
		_ = l.Close()
	}
	s.cmd = c.command(s.ctx, "run", "-config", "stdin:")
	s.cmd.Stdin = bytes.NewReader(b)
	diagnostics := &redactedDiagnostics{emit: c.log}
	s.cmd.Stdout, s.cmd.Stderr = diagnostics, diagnostics
	if err := s.cmd.Start(); err != nil {
		return nil, errors.New("could not execute the installed Xray engine")
	}
	releaseGuard, guardErr := guardProcess(s.cmd)
	if guardErr != nil {
		_ = s.cmd.Process.Kill()
		_ = s.cmd.Wait()
		s.cmd = nil
		return nil, errors.New("could not isolate the lifetime of the Xray process")
	}
	go func() {
		_ = s.cmd.Wait()
		releaseGuard()
		s.closeNetwork()
		close(s.done)
		select {
		case <-s.stopping:
		default:
			c.log("error", "Xray engine exited; its proxy listeners were closed")
		}
	}()
	if err := s.openControl(ctx); err != nil {
		return nil, err
	}
	if d.tun {
		if err := s.waitForTUN(ctx); err != nil {
			return nil, err
		}
	}
	for _, g := range restore {
		if g.Type == "select" && g.Selected != "" {
			if err := s.selectGroup(ctx, g.Name, g.Selected); err != nil {
				return nil, err
			}
		}
	}
	for i, l := range s.listeners {
		go s.accept(l, loopback(backends[i]), d.listeners[i].Tag)
	}
	return s, nil
}

func (s *instance) waitForTUN(ctx context.Context) error {
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		i, err := net.InterfaceByName(systemTUNName)
		if err == nil && i.Flags&net.FlagUp != 0 {
			addresses, _ := i.Addrs()
			var v4, v6 bool
			for _, address := range addresses {
				v4 = v4 || address.String() == "172.31.255.1/30"
				v6 = v6 || address.String() == "fdfe:dcba:9876::1/126"
			}
			if v4 && v6 {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return errors.New("the Xray TUN interface did not become ready")
		case <-s.done:
			return errors.New("Xray exited before its TUN interface became ready")
		case <-ticker.C:
		}
	}
}

func (c *Core) Stop() error {
	c.life.Lock()
	defer c.life.Unlock()
	c.stop()
	return nil
}

func (c *Core) stop() {
	c.mu.Lock()
	s := c.live
	c.live = nil
	c.mu.Unlock()
	if s != nil {
		s.stop()
		c.log("info", "Xray proxy stopped")
	}
}

func (s *instance) stop() {
	close(s.stopping)
	s.closeNetwork()
	if s.manage != nil {
		_ = s.manage.Close()
	}
	if s.cmd != nil && s.cmd.Process != nil {
		<-s.done
	}
}

func (c *Core) Groups() ([]core.GroupState, error) {
	s := c.current()
	if s == nil {
		return nil, core.ErrNotRunning
	}
	s.groupsMu.RLock()
	groups := slices.Clone(s.groups)
	for i := range groups {
		groups[i].Members = slices.Clone(groups[i].Members)
		groups[i].Unhealthy = maps.Clone(groups[i].Unhealthy)
		groups[i].Scores = maps.Clone(groups[i].Scores)
		if last := groups[i].LastSwitch; last != nil {
			copied := *last
			groups[i].LastSwitch = &copied
		}
	}
	s.groupsMu.RUnlock()
	if s.auto {
		ctx, cancel := context.WithTimeout(s.ctx, 500*time.Millisecond)
		defer cancel()
		s.addObserved(ctx, groups)
	}
	return groups, nil
}

func (c *Core) Select(group, member string) error {
	s := c.current()
	if s == nil {
		return core.ErrNotRunning
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	return s.selectGroup(ctx, group, member)
}

func (c *Core) Totals() (int64, int64, error) {
	s := c.current()
	if s == nil {
		return 0, 0, core.ErrNotRunning
	}
	return s.up.Load(), s.down.Load(), nil
}

func (c *Core) Connections() ([]core.Connection, error) {
	s := c.current()
	if s == nil {
		return nil, core.ErrNotRunning
	}
	return s.connections(), nil
}

func (c *Core) ConnectionCount() (int, error) {
	s := c.current()
	if s == nil {
		return 0, core.ErrNotRunning
	}
	return s.count(), nil
}

func (c *Core) CloseConnection(id string) error {
	s := c.current()
	if s == nil {
		return core.ErrNotRunning
	}
	return s.closeConnection(id)
}

var (
	_ core.Core        = (*Core)(nil)
	_ core.Stats       = (*Core)(nil)
	_ core.ConnCounter = (*Core)(nil)
	_ core.LogSource   = (*Core)(nil)
)
