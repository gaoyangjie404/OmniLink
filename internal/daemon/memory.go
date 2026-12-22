package daemon

import (
	"os"
	"runtime"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
)

// Memory is GET /v1/memory: this process's resident memory, plus the
// core process's when the core is an external engine (Xray, Concord).
// A built-in core (sing-box, mihomo) shares this process, so its
// memory is already inside AppBytes and CoreBytes stays absent; it is
// absent too while an external core is off or cannot be measured.
func (s *Service) Memory() api.MemoryInfo {
	s.mu.Lock()
	name := s.prof.CoreName()
	s.mu.Unlock()
	out := api.MemoryInfo{
		AppBytes:    selfRSS(),
		CoreBuiltin: name != profile.CoreXray && name != profile.CoreConcord,
		CoreName:    name,
	}
	if out.CoreBuiltin {
		return out
	}
	if p, ok := s.activeCore().(core.Processer); ok {
		if pid := p.ProcessPID(); pid > 0 {
			if rss, ok := processRSS(pid); ok {
				out.CoreBytes = &rss
			}
		}
	}
	return out
}

// selfRSS is this process's resident set size. Where the OS reading
// fails (an unusual platform), the Go runtime's total obtained memory
// stands in: larger than the resident set, but the right order.
func selfRSS() int64 {
	if rss, ok := processRSS(os.Getpid()); ok && rss > 0 {
		return rss
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.Sys)
}
