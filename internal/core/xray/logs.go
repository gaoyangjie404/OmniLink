package xray

import (
	"bytes"
	"strings"
	"sync"
	"time"
)

// redactedDiagnostics consumes native diagnostics without forwarding the
// engine's text. A raw error can contain credentials, addresses, or an
// authenticated URL in arbitrary formats; a fixed category cannot.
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
	case strings.Contains(s, "[Error]"), strings.HasPrefix(s, "Failed to start:"):
		level, msg = "error", "Xray reported an engine error (details redacted)"
	case strings.Contains(s, "[Warning]"):
		level, msg = "warn", "Xray reported an engine warning (details redacted)"
	default:
		return
	}
	if strings.Contains(s, "address already in use") {
		msg = "Xray could not bind an internal listener because its address was taken"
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
