// Package mihomo drives an external mihomo (Clash.Meta) binary as a
// Linker proxy core: the daemon writes the compiled YAML config, runs
// the binary as a subprocess and talks to its external-controller API.
//
// The binary is not bundled. It is found, in order, at:
//
//   - $LINKER_MIHOMO_BIN
//   - mihomo (mihomo.exe on Windows) beside the Linker executable
//   - mihomo (mihomo.exe) in the data directory given to New
//   - mihomo on PATH
//
// A missing binary is a clear error naming those places; nothing is
// downloaded automatically.
package mihomo

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/core"
	"gopkg.in/yaml.v3"
)

// Core is a mihomo subprocess plus its external-controller client.
type Core struct {
	// dir is the data directory: the config file and mihomo's own
	// state (geo databases, cache) live under dir/mihomo.
	dir string
	// bin overrides binary discovery (tests).
	bin string
	// client talks to the external controller; tests point it at a
	// fake controller and skip the subprocess.
	client *http.Client

	mu      sync.Mutex
	cmd     *exec.Cmd
	done    chan error
	ctrl    string // external-controller address of the running core
	secret  string
	version string
	sink    func(core.LogLine)
}

// New returns a mihomo core keeping its files under dir (the daemon's
// home). The binary is looked up when the core is checked or started.
func New(dir string) *Core {
	return &Core{dir: dir, client: &http.Client{Timeout: 10 * time.Second}}
}

// Name implements core.Core.
func (c *Core) Name() string { return "mihomo" }

// Version implements core.Core: the running binary's version, or the
// discovered binary's when it is not running ("" when neither works).
func (c *Core) Version() string {
	c.mu.Lock()
	v := c.version
	c.mu.Unlock()
	if v != "" {
		return v
	}
	if bin, err := c.binary(); err == nil {
		if out, err := exec.Command(bin, "-v").Output(); err == nil {
			return parseVersion(string(out))
		}
	}
	return ""
}

var versionRe = regexp.MustCompile(`v?\d+\.\d+\.\d+[-+][0-9A-Za-z.-]*|v?\d+\.\d+\.\d+`)

func parseVersion(out string) string {
	return versionRe.FindString(out)
}

// binary finds the mihomo executable or explains where to put it.
func (c *Core) binary() (string, error) {
	if c.bin != "" {
		return c.bin, nil
	}
	if v := os.Getenv("LINKER_MIHOMO_BIN"); v != "" {
		if _, err := os.Stat(v); err == nil {
			return v, nil
		}
		return "", fmt.Errorf("LINKER_MIHOMO_BIN=%s does not exist; point it at the mihomo binary or unset it", v)
	}
	name := "mihomo"
	if runtime.GOOS == "windows" {
		name = "mihomo.exe"
	}
	var looked []string
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), name)
		looked = append(looked, p)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	if c.dir != "" {
		p := filepath.Join(c.dir, name)
		looked = append(looked, p)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("mihomo binary not found: put %s beside the Linker executable or in the data folder (%s), install it on PATH, or set LINKER_MIHOMO_BIN; download it from https://github.com/MetaCubeX/mihomo/releases",
		name, strings.Join(looked, " or "))
}

// workDir is mihomo's home: config, geo databases and cache.
func (c *Core) workDir() string {
	if c.dir == "" {
		return filepath.Join(os.TempDir(), "linker-mihomo")
	}
	return filepath.Join(c.dir, "mihomo")
}

func (c *Core) configPath() string { return filepath.Join(c.workDir(), "config.yaml") }

// controllerOf reads external-controller and secret out of a compiled
// config, so Start knows where to talk to the subprocess it launches.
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

// writeConfig stores config with mode 0600 (it holds node credentials).
func (c *Core) writeConfig(config []byte) (string, error) {
	dir := c.workDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := c.configPath()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, config, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}
	return path, nil
}

// Check implements core.Core: mihomo -t against the config, without
// starting it. A missing binary is reported as such.
func (c *Core) Check(config []byte) error {
	bin, err := c.binary()
	if err != nil {
		return err
	}
	path, err := c.writeConfig(config)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "-t", "-f", path, "-d", c.workDir()).CombinedOutput()
	if err != nil {
		return fmt.Errorf("mihomo rejected the config: %s", lastLines(string(out), 6))
	}
	return nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "; ")
}

// Start implements core.Core. Starting a running core replaces its
// config: the subprocess is restarted, since mihomo's reload endpoint
// cannot change listeners or TUN.
func (c *Core) Start(config []byte) error {
	addr, secret, err := controllerOf(config)
	if err != nil {
		return err
	}
	if addr == "" {
		return errors.New("mihomo config has no external-controller; Linker cannot drive it")
	}
	bin, err := c.binary()
	if err != nil {
		return err
	}
	path, err := c.writeConfig(config)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopLocked()
	cmd := exec.Command(bin, "-f", path, "-d", c.workDir())
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting mihomo: %w", err)
	}
	c.cmd, c.ctrl, c.secret = cmd, addr, secret
	c.done = make(chan error, 1)
	go c.pumpLogs(stdout)
	go c.pumpLogs(stderr)
	go func() { c.done <- cmd.Wait() }()
	if err := c.waitReadyLocked(15 * time.Second); err != nil {
		c.stopLocked()
		return err
	}
	if v, err := c.apiVersionLocked(); err == nil {
		c.version = v
	}
	return nil
}

// waitReadyLocked polls the controller until it answers or the process
// exits. Callers hold c.mu.
func (c *Core) waitReadyLocked(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		select {
		case err := <-c.done:
			c.cmd = nil
			return fmt.Errorf("mihomo exited while starting: %v (see the core log)", err)
		default:
		}
		if _, err := c.apiVersionLocked(); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("mihomo did not answer its controller at %s within %s", c.ctrl, timeout)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Stop implements core.Core.
func (c *Core) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopLocked()
	return nil
}

func (c *Core) stopLocked() {
	if c.cmd == nil || c.cmd.Process == nil {
		c.cmd = nil
		return
	}
	_ = c.cmd.Process.Kill()
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
	}
	c.cmd = nil
}

// Running implements core.Core.
func (c *Core) Running() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cmd == nil {
		return false
	}
	select {
	case <-c.done:
		c.cmd = nil
		return false
	default:
		return true
	}
}

// SetLogSink implements core.LogSource.
func (c *Core) SetLogSink(sink func(core.LogLine)) {
	c.mu.Lock()
	c.sink = sink
	c.mu.Unlock()
}

// pumpLogs forwards the subprocess output to the log sink. mihomo lines
// look like: time="..." level=info msg="...".
func (c *Core) pumpLogs(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := parseLogLine(sc.Text())
		c.mu.Lock()
		sink := c.sink
		c.mu.Unlock()
		if sink != nil {
			sink(line)
		}
	}
}

var logRe = regexp.MustCompile(`level=(\w+)\s+msg="((?:[^"\\]|\\.)*)"`)

func parseLogLine(s string) core.LogLine {
	line := core.LogLine{Time: time.Now(), Level: "info", Text: strings.TrimSpace(s)}
	if m := logRe.FindStringSubmatch(s); m != nil {
		line.Level = m[1]
		if unq, err := strconv.Unquote(`"` + m[2] + `"`); err == nil {
			line.Text = unq
		} else {
			line.Text = m[2]
		}
	}
	if line.Level == "warning" {
		line.Level = "warn"
	}
	return line
}

// --- external-controller client ---

func (c *Core) apiLocked(ctx context.Context, method, path string, body io.Reader, out any) error {
	if c.ctrl == "" {
		return core.ErrNotRunning
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://"+c.ctrl+path, body)
	if err != nil {
		return err
	}
	if c.secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.secret)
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

func (c *Core) apiVersionLocked() (string, error) {
	var v struct {
		Version string `json:"version"`
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := c.apiLocked(ctx, http.MethodGet, "/version", nil, &v); err != nil {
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
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cmd == nil && c.ctrl == "" {
		return nil, core.ErrNotRunning
	}
	var res struct {
		Proxies map[string]proxy `json:"proxies"`
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.apiLocked(ctx, http.MethodGet, "/proxies", nil, &res); err != nil {
		return nil, err
	}
	var groups []core.GroupState
	for _, p := range res.Proxies {
		typ := groupType(p.Type)
		if typ == "" {
			continue
		}
		groups = append(groups, core.GroupState{
			Name: p.Name, Type: typ, Members: p.All, Selected: p.Now, Now: p.Now,
		})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Name < groups[j].Name })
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
	c.mu.Lock()
	defer c.mu.Unlock()
	body, _ := json.Marshal(map[string]string{"name": member})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return c.apiLocked(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), strings.NewReader(string(body)), nil)
}

// Test implements core.Core: one delay request per name, in parallel.
func (c *Core) Test(ctx context.Context, names []string, testURL string, timeout time.Duration) ([]core.Delay, error) {
	if testURL == "" {
		testURL = "https://www.gstatic.com/generate_204"
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	out := make([]core.Delay, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func(i int, name string) {
			defer wg.Done()
			out[i] = c.testOne(ctx, name, testURL, timeout)
		}(i, name)
	}
	wg.Wait()
	return out, nil
}

func (c *Core) testOne(ctx context.Context, name, testURL string, timeout time.Duration) core.Delay {
	q := url.Values{"url": {testURL}, "timeout": {strconv.Itoa(int(timeout.Milliseconds()))}}
	c.mu.Lock()
	ctrl, secret := c.ctrl, c.secret
	c.mu.Unlock()
	if ctrl == "" {
		return core.Delay{Name: name, Error: core.ErrNotRunning.Error()}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout+5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://"+ctrl+"/proxies/"+url.PathEscape(name)+"/delay?"+q.Encode(), nil)
	if err != nil {
		return core.Delay{Name: name, Error: err.Error()}
	}
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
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
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctrl == "" {
		return nil, core.ErrNotRunning
	}
	var res connections
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.apiLocked(ctx, http.MethodGet, "/connections", nil, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Totals implements core.Stats.
func (c *Core) Totals() (up, down int64, err error) {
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
	res, err := c.fetchConnections()
	if err != nil {
		return 0, err
	}
	return len(res.Connections), nil
}

// CloseConnection implements core.Stats.
func (c *Core) CloseConnection(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	path := "/connections"
	if id != "" {
		path += "/" + url.PathEscape(id)
	}
	return c.apiLocked(ctx, http.MethodDelete, path, nil, nil)
}

var (
	_ core.Core        = (*Core)(nil)
	_ core.Stats       = (*Core)(nil)
	_ core.ConnCounter = (*Core)(nil)
	_ core.LogSource   = (*Core)(nil)
)
