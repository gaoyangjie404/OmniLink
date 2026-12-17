// The desktop workers speak the existing core RPC over inherited streams.
// No TCP listener, writable executable search path or privileged broker is used.
package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/core"
)

const processProtocol = 1
const processProtocolPath = "/process-protocol"

// OrdinaryWorkerAllowed rejects privileged and service account execution.
func OrdinaryWorkerAllowed() bool { return ordinaryUser() }

// stream connects an inherited pair of byte streams to HTTP's deadline-aware
// net.Conn. EOF in either direction shuts down both halves.
func stream(r io.Reader, w io.Writer) net.Conn {
	left, right := net.Pipe()
	go func() { _, _ = io.Copy(right, r); _ = right.Close() }()
	go func() { _, _ = io.Copy(w, right); _ = right.Close() }()
	return left
}

type workerListener struct {
	conn     net.Conn
	done     chan struct{}
	once     sync.Once
	accepted bool
}

func (l *workerListener) Accept() (net.Conn, error) {
	if !l.accepted {
		l.accepted = true
		return &workerConn{Conn: l.conn, owner: l}, nil
	}
	<-l.done
	return nil, net.ErrClosed
}
func (l *workerListener) Addr() net.Addr { return l.conn.LocalAddr() }
func (l *workerListener) Close() error {
	l.once.Do(func() { close(l.done); _ = l.conn.Close() })
	return nil
}

type workerConn struct {
	net.Conn
	owner *workerListener
}

func (c *workerConn) Close() error { return c.owner.Close() }

// ServeProcess is the entry point shared by the two core worker executables.
func ServeProcess(c core.Core, r io.Reader, w io.Writer) error {
	if !ordinaryUser() {
		return errors.New("desktop core workers cannot run elevated")
	}
	handler := Handler(c)
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+processProtocolPath, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(processProtocol)
	})
	// These calls are intentionally only available to the ordinary worker,
	// not to clients of the privileged helper.
	mux.HandleFunc("POST /process-check-rules", func(w http.ResponseWriter, r *http.Request) {
		var q startReq
		var rules []string
		err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&q)
		if err == nil {
			if rc, ok := c.(core.RuleChecker); ok {
				rules, err = rc.CheckRules(q.Config)
			} else {
				err = c.Check(q.Config)
			}
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(errResp{Error: err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(rules)
	})
	mux.Handle("/", handler)
	l := &workerListener{conn: stream(r, w), done: make(chan struct{})}
	defer l.Close()
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	err := server.Serve(l)
	if errors.Is(err, net.ErrClosed) || errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

type workerSession struct {
	client *Client
	stop   func()
}

func spawnWorker(exe string, args []string) (*workerSession, error) {
	if !ordinaryUser() {
		return nil, errors.New("desktop core workers cannot run elevated")
	}
	if !filepath.IsAbs(exe) {
		return nil, errors.New("core worker path must be absolute")
	}
	cmd := exec.Command(exe, args...)
	prepareWorkerCommand(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		_ = in.Close()
		return nil, err
	}
	// Core diagnostics are pulled by RPC; never let worker stdout carry logs.
	cmd.Stderr = io.Discard
	if err = cmd.Start(); err != nil {
		_ = in.Close()
		_ = out.Close()
		return nil, err
	}
	conn := stream(out, in)
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); _ = conn.Close(); close(done) }()
	var once sync.Once
	client := &Client{hc: &http.Client{Transport: &http.Transport{
		MaxConnsPerHost: 1,
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			var selected net.Conn
			once.Do(func() { selected = conn })
			if selected == nil {
				return nil, errors.New("core worker channel has closed")
			}
			return selected, nil
		},
	}}}
	return &workerSession{client: client, stop: func() {
		_ = conn.Close()
		_ = in.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}}, nil
}

// Process presents a separately installed ordinary-user worker as a Core.
type Process struct {
	name, exe string
	args      []string

	life           sync.Mutex
	mu             sync.RWMutex
	session        *workerSession
	version, level string
	sink           func(core.LogLine)
	updates        *workerUpdates
	rejected       map[string]bool
}

func NewProcess(name, exe string, args ...string) *Process {
	return &Process{name: name, exe: exe, args: append([]string(nil), args...)}
}
func (p *Process) Name() string            { return p.name }
func (p *Process) current() *workerSession { p.mu.RLock(); defer p.mu.RUnlock(); return p.session }
func (p *Process) open(executable string) (*workerSession, error) {
	s, err := spawnWorker(executable, p.args)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var protocol int
	var info infoResp
	if err = s.client.call(ctx, processProtocolPath, nil, &protocol); err == nil && protocol != processProtocol {
		err = fmt.Errorf("incompatible core worker protocol %d", protocol)
	}
	if err == nil {
		err = s.client.call(ctx, "/info", nil, &info)
	}
	if err == nil && info.Name != p.name {
		err = fmt.Errorf("expected %s worker, got %s", p.name, info.Name)
	}
	if err != nil {
		s.stop()
		return nil, err
	}
	p.mu.Lock()
	p.version = info.Version
	p.mu.Unlock()
	return s, nil
}
func (p *Process) Version() string { p.mu.RLock(); defer p.mu.RUnlock(); return p.version }
func (p *Process) Running() bool {
	s := p.current()
	if s == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var info infoResp
	return s.client.call(ctx, "/info", nil, &info) == nil && info.Running
}
func (p *Process) Ping(ctx context.Context) error {
	s := p.current()
	if s == nil {
		return core.ErrNotRunning
	}
	return s.client.Ping(ctx)
}

// tryWorker tries the newly staged version, the last healthy version, then
// the installation's original worker. Failed candidates are not retried in
// this app session, and the last healthy marker is not changed on failure.
func (p *Process) tryWorker(test func(*Client) error, retain bool) (*workerSession, error) {
	var candidates []*workerCandidate
	if p.updates != nil {
		candidates = []*workerCandidate{p.updates.pending, p.updates.good, p.updates.previous}
	}
	for _, c := range candidates {
		if c == nil || p.rejected[c.path] {
			continue
		}
		if c.check() {
			s, err := p.open(c.path)
			if err == nil {
				if err = test(s.client); err == nil {
					if retain {
						p.updates.accept(c)
						return s, nil
					}
					s.stop()
					return nil, nil
				}
				s.stop()
			}
		}
		if p.rejected == nil {
			p.rejected = make(map[string]bool)
		}
		p.rejected[c.path] = true
	}
	s, err := p.open(p.exe)
	if err != nil {
		return nil, err
	}
	if err = test(s.client); err != nil {
		s.stop()
		return nil, err
	}
	if !retain {
		s.stop()
		return nil, nil
	}
	return s, nil
}

func (p *Process) withWorker(fn func(*Client) error) error {
	p.life.Lock()
	defer p.life.Unlock()
	if s := p.current(); s != nil {
		return fn(s.client)
	}
	_, err := p.tryWorker(fn, false)
	return err
}
func (p *Process) Check(config []byte) error {
	return p.withWorker(func(c *Client) error { return c.Check(config) })
}
func (p *Process) CheckRules(config []byte) (rules []string, err error) {
	err = p.withWorker(func(c *Client) error { return c.slow("/process-check-rules", startReq{Config: config}, &rules) })
	return
}
func (p *Process) Start(config []byte) error {
	p.life.Lock()
	defer p.life.Unlock()
	if s := p.current(); s != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		ping := s.client.Ping(ctx)
		cancel()
		if ping == nil {
			return s.client.Start(config)
		}
		p.mu.Lock()
		p.session = nil
		p.mu.Unlock()
		s.stop()
	}
	s, err := p.tryWorker(func(c *Client) error {
		if err := c.Start(config); err != nil {
			return err
		}
		if !c.Running() {
			return errors.New("core worker did not become ready")
		}
		return nil
	}, true)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.session = s
	p.mu.Unlock()
	go p.pollLogs(s)
	return nil
}
func (p *Process) Stop() error {
	p.life.Lock()
	defer p.life.Unlock()
	s := p.current()
	if s == nil {
		return nil
	}
	p.mu.Lock()
	p.session = nil
	p.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.client.call(ctx, "/stop", nil, nil)
	s.stop()
	return nil
}
func (p *Process) SetLogSink(fn func(core.LogLine)) { p.mu.Lock(); defer p.mu.Unlock(); p.sink = fn }
func (p *Process) SetLogLevel(level string)         { p.mu.Lock(); defer p.mu.Unlock(); p.level = level }
func (p *Process) pollLogs(s *workerSession) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	var since int64
	for range t.C {
		if p.current() != s {
			return
		}
		p.mu.RLock()
		sink, level := p.sink, p.level
		p.mu.RUnlock()
		if sink == nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		lines, next, _, err := s.client.Logs(ctx, since, level)
		cancel()
		if err != nil {
			continue
		}
		for _, l := range lines {
			sink(l.LogLine)
		}
		since = next
	}
}

func (p *Process) Groups() ([]core.GroupState, error) {
	s := p.current()
	if s == nil {
		return nil, core.ErrNotRunning
	}
	return s.client.Groups()
}

func (p *Process) Select(group, member string) error {
	s := p.current()
	if s == nil {
		return core.ErrNotRunning
	}
	return s.client.Select(group, member)
}

func (p *Process) Test(ctx context.Context, names []string, url string, timeout time.Duration) ([]core.Delay, error) {
	s := p.current()
	if s == nil {
		return nil, core.ErrNotRunning
	}
	return s.client.Test(ctx, names, url, timeout)
}

func (p *Process) ProbeGroup(ctx context.Context, group, dest string, dryRun bool) (core.GroupProbe, error) {
	s := p.current()
	if s == nil {
		return core.GroupProbe{}, core.ErrNotRunning
	}
	return s.client.ProbeGroup(ctx, group, dest, dryRun)
}

func (p *Process) Totals() (int64, int64, error) {
	s := p.current()
	if s == nil {
		return 0, 0, core.ErrNotRunning
	}
	return s.client.Totals()
}

func (p *Process) Connections() ([]core.Connection, error) {
	s := p.current()
	if s == nil {
		return nil, core.ErrNotRunning
	}
	return s.client.Connections()
}

func (p *Process) ConnectionCount() (int, error) {
	s := p.current()
	if s == nil {
		return 0, core.ErrNotRunning
	}
	return s.client.ConnectionCount()
}

func (p *Process) ClosedConnections(since uint64) ([]core.Connection, uint64, error) {
	s := p.current()
	if s == nil {
		return nil, since, core.ErrNotRunning
	}
	return s.client.ClosedConnections(since)
}

func (p *Process) CloseConnection(id string) error {
	s := p.current()
	if s == nil {
		return core.ErrNotRunning
	}
	return s.client.CloseConnection(id)
}

func (p *Process) Fetch(ctx context.Context, outbound, url string) ([]byte, error) {
	s := p.current()
	if s == nil {
		return nil, core.ErrNotRunning
	}
	return s.client.Fetch(ctx, outbound, url)
}

func (p *Process) Download(ctx context.Context, outbound, url string, max int64) (int64, time.Duration, error) {
	s := p.current()
	if s == nil {
		return 0, 0, core.ErrNotRunning
	}
	return s.client.Download(ctx, outbound, url, max)
}

func (p *Process) Probe(ctx context.Context, outbound string, req core.ProbeRequest) (core.ProbeResponse, error) {
	s := p.current()
	if s == nil {
		return core.ProbeResponse{}, core.ErrNotRunning
	}
	return s.client.Probe(ctx, outbound, req)
}

func (p *Process) QueryDNS(ctx context.Context, name, qtype string) (*core.DNSResponse, error) {
	s := p.current()
	if s == nil {
		return nil, core.ErrNotRunning
	}
	return s.client.QueryDNS(ctx, name, qtype)
}
