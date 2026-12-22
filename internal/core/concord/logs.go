package concord

import (
	"bytes"
	"strings"
	"sync"
	"time"
)

// redactedDiagnostics consumes the engine's stderr without forwarding
// its text, as the Xray adapter does: a raw line can carry node names
// and subscription details, a fixed category cannot. Skipped-node
// detail reaches the person through core.Warner instead.
type redactedDiagnostics struct {
	mu   sync.Mutex
	buf  []byte
	last map[string]time.Time
	emit func(level, message string)
}

func (l *redactedDiagnostics) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := len(p)
	for len(p) != 0 {
		line, rest, complete := bytes.Cut(p, []byte{'\n'})
		const maxPrefix = 512
		l.buf = append(l.buf, line[:min(len(line), maxPrefix-len(l.buf))]...)
		if complete {
			l.line(string(l.buf))
			l.buf = l.buf[:0]
		}
		p = rest
	}
	return n, nil
}

func (l *redactedDiagnostics) line(s string) {
	var level, msg string
	switch {
	case strings.Contains(s, "address already in use"):
		level, msg = "error", "Concord could not bind a listener because its address was taken"
	case strings.Contains(s, "start download"):
		level, msg = "info", "Concord is downloading its geo databases"
	case strings.HasPrefix(s, "[ERROR]"):
		level, msg = "error", "Concord reported an engine error (details redacted)"
	case strings.HasPrefix(s, "[WARNING]"):
		level, msg = "warn", "Concord reported an engine warning (details redacted; skipped nodes are listed with the switch warnings)"
	default:
		return
	}
	now := time.Now()
	if now.Sub(l.last[msg]) < 2*time.Second {
		return
	}
	if l.last == nil {
		l.last = make(map[string]time.Time)
	}
	l.last[msg] = now
	l.emit(level, msg)
}
