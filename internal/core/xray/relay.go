package xray

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chenhg5/linker/internal/core"
)

type trackedConn struct {
	info        core.Connection
	front, back net.Conn
	upload      atomic.Int64
	download    atomic.Int64
}

type metrics struct {
	mu       sync.Mutex
	active   map[string]*trackedConn
	sequence atomic.Uint64
	up, down atomic.Int64
}

type countWriter struct {
	w    io.Writer
	a, b *atomic.Int64
}

func (w countWriter) Write(p []byte) (int, error) {
	n, err := w.w.Write(p)
	w.a.Add(int64(n))
	w.b.Add(int64(n))
	return n, err
}

func (s *instance) accept(front net.Listener, target, tag string) {
	for {
		c, err := front.Accept()
		if err != nil {
			return
		}
		go s.relay(c, target, tag)
	}
}

func (s *instance) relay(front net.Conn, target, tag string) {
	defer front.Close()
	// Register before dialing so Stop can close the initial client socket
	// as well. The dial is bounded and cancels with the runtime.
	host, port, _ := net.SplitHostPort(front.RemoteAddr().String())
	id := fmt.Sprintf("xray-%s-%d", s.id, s.sequence.Add(1))
	entry := &trackedConn{info: core.Connection{ID: id, Network: "tcp", Inbound: tag,
		SourceIP: host, SourcePort: port, Start: time.Now()}, front: front}
	s.metrics.mu.Lock()
	if s.ctx.Err() != nil {
		s.metrics.mu.Unlock()
		return
	}
	s.active[id] = entry
	s.metrics.mu.Unlock()
	defer func() {
		s.metrics.mu.Lock()
		delete(s.active, id)
		s.metrics.mu.Unlock()
	}()

	backend, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(s.ctx, "tcp4", target)
	if err != nil {
		return
	}
	defer backend.Close()
	s.metrics.mu.Lock()
	if s.ctx.Err() != nil || s.active[id] != entry {
		s.metrics.mu.Unlock()
		return
	}
	entry.back = backend
	s.metrics.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, err := io.Copy(countWriter{backend, &entry.upload, &s.up}, front)
		if err != nil {
			_ = backend.Close()
		} else {
			halfClose(backend)
		}
	}()
	_, err = io.Copy(countWriter{front, &entry.download, &s.down}, backend)
	if err != nil {
		_ = front.Close()
	} else {
		halfClose(front)
	}
	<-done
}

func halfClose(c net.Conn) {
	if tcp, ok := c.(interface{ CloseWrite() error }); ok {
		_ = tcp.CloseWrite()
	} else {
		_ = c.Close()
	}
}

func (s *instance) count() int {
	s.metrics.mu.Lock()
	defer s.metrics.mu.Unlock()
	return len(s.active)
}

func (s *instance) connections() []core.Connection {
	s.metrics.mu.Lock()
	defer s.metrics.mu.Unlock()
	out := make([]core.Connection, 0, len(s.active))
	for _, c := range s.active {
		info := c.info
		info.Upload, info.Download = c.upload.Load(), c.download.Load()
		out = append(out, info)
	}
	slices.SortFunc(out, func(a, b core.Connection) int { return a.Start.Compare(b.Start) })
	return out
}

func (s *instance) closeConnection(id string) error {
	s.metrics.mu.Lock()
	defer s.metrics.mu.Unlock()
	if id != "" && s.active[id] == nil {
		return errors.New("Xray connection is not open")
	}
	for key, e := range s.active {
		if id != "" && key != id {
			continue
		}
		delete(s.active, key)
		_ = e.front.Close()
		if e.back != nil {
			_ = e.back.Close()
		}
	}
	return nil
}

func (s *instance) closeNetwork() {
	s.cancel()
	for _, l := range s.listeners {
		_ = l.Close()
	}
	_ = s.closeConnection("")
}

func reservePort() (net.Listener, int, error) {
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, 0, err
	}
	return l, l.Addr().(*net.TCPAddr).Port, nil
}

func loopback(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

func unusedPort(t interface{ Fatal(...any) }) int {
	l, port, err := reservePort()
	if err != nil {
		t.Fatal(err)
	}
	_ = l.Close()
	return port
}
