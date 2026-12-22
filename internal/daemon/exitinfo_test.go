package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/node"
	"github.com/chenhg5/linker/internal/profile"
)

func TestClassifyExit(t *testing.T) {
	for _, c := range []struct {
		name    string
		risk    ipQueryRisk
		via     string
		typ     string
		quality string
	}{
		{"home", ipQueryRisk{RiskScore: 5}, api.ExitViaDirect, api.ExitHome, api.ExitQualityGood},
		{"home through a node", ipQueryRisk{}, api.ExitViaNode, api.ExitHome, api.ExitQualityGood},
		{"mobile", ipQueryRisk{IsMobile: true}, api.ExitViaDirect, api.ExitMobile, api.ExitQualityGood},
		{"mobile through a node", ipQueryRisk{IsMobile: true, IsDatacenter: true}, api.ExitViaNode, api.ExitMobile, api.ExitQualityMid},
		{"airport", ipQueryRisk{IsDatacenter: true, RiskScore: 40}, api.ExitViaNode, api.ExitAirport, api.ExitQualityMid},
		{"datacenter direct", ipQueryRisk{IsDatacenter: true}, api.ExitViaDirect, api.ExitDatacenter, api.ExitQualityMid},
		{"proxy is bad", ipQueryRisk{IsProxy: true}, api.ExitViaNode, api.ExitHome, api.ExitQualityBad},
		{"vpn is bad", ipQueryRisk{IsVPN: true, IsDatacenter: true}, api.ExitViaNode, api.ExitAirport, api.ExitQualityBad},
		{"tor is bad", ipQueryRisk{IsTor: true}, api.ExitViaDirect, api.ExitHome, api.ExitQualityBad},
		{"high risk is bad", ipQueryRisk{RiskScore: 70}, api.ExitViaNode, api.ExitHome, api.ExitQualityBad},
		{"risk 69 is not bad", ipQueryRisk{RiskScore: 69}, api.ExitViaNode, api.ExitHome, api.ExitQualityGood},
	} {
		typ, quality := classifyExit(c.risk, c.via)
		if typ != c.typ || quality != c.quality {
			t.Errorf("%s: %s/%s, want %s/%s", c.name, typ, quality, c.typ, c.quality)
		}
	}
}

func TestParseIPQuery(t *testing.T) {
	class, err := parseIPQuery([]byte(`{"ip":"203.0.113.7","isp":{"asn":"AS906","org":"DMIT","isp":"DMIT Inc"},` +
		`"location":{"country_code":"us","city":"Los Angeles"},"risk":{"is_datacenter":true,"risk_score":33}}`))
	if err != nil {
		t.Fatal(err)
	}
	if class.IP != "203.0.113.7" || class.Country != "US" || class.City != "Los Angeles" || class.Org != "DMIT" ||
		!class.Risk.IsDatacenter || class.Risk.RiskScore != 33 {
		t.Fatalf("class %+v", class)
	}
	// org falls back to isp; an answer without a readable IP is refused.
	class, err = parseIPQuery([]byte(`{"ip":"2001:db8::1","isp":{"isp":"Example Telecom"},"location":{},"risk":{"is_mobile":true}}`))
	if err != nil || class.Org != "Example Telecom" || !class.Risk.IsMobile {
		t.Fatalf("class %+v err %v", class, err)
	}
	for _, bad := range []string{`{}`, `{"ip":"not-an-ip"}`, `not json`} {
		if _, err := parseIPQuery([]byte(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

// ipQueryServer answers like ipquery: /?format=json for the caller,
// /<ip> for a named exit. hits counts the requests.
func ipQueryServer(t *testing.T, answers map[string]string, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		ip := strings.TrimPrefix(r.URL.Path, "/")
		if ip == "" {
			ip = "caller"
		}
		body, ok := answers[ip]
		if !ok {
			http.Error(w, "no such ip", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func exitInfoService(t *testing.T, home, ipQueryURL string) *Service {
	t.Helper()
	s, err := New(Config{Home: home, Core: nopCore{}, SystemProxy: nopProxy{}, IPQueryURL: ipQueryURL})
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.prof.Proxies = append(s.prof.Proxies, profile.ProxyEntry{
		Node: node.Node{Name: "hk", Type: node.TypeSOCKS, Server: "198.51.100.1", Port: 1080},
	})
	s.mu.Unlock()
	return s
}

// A node's cached exit IP is classified even while the core is off,
// the answer is cached on disk, and a second ask does not re-ask
// ipquery until forced.
func TestExitInfoNodeFromCache(t *testing.T) {
	var hits atomic.Int32
	srv := ipQueryServer(t, map[string]string{
		"203.0.113.7": `{"ip":"203.0.113.7","isp":{"org":"DMIT"},"location":{"country_code":"US","city":"Los Angeles"},"risk":{"is_datacenter":true,"risk_score":20}}`,
	}, &hits)
	home := t.TempDir()
	s := exitInfoService(t, home, srv.URL)
	s.regions.put("hk", api.Region{Country: "US", City: "Los Angeles", IP: "203.0.113.7", CheckedAt: time.Now().UTC()})

	out, err := s.ExitInfo(context.Background(), "hk", false)
	if err != nil {
		t.Fatal(err)
	}
	if out.IP != "203.0.113.7" || out.Country != "US" || out.City != "Los Angeles" || out.Org != "DMIT" ||
		out.Type != api.ExitAirport || out.Quality != api.ExitQualityMid || out.Via != api.ExitViaNode || out.Error != "" {
		t.Fatalf("out %+v", out)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits %d, want 1", hits.Load())
	}
	// Cached: no second request, same checked_at.
	again, err := s.ExitInfo(context.Background(), "hk", false)
	if err != nil || hits.Load() != 1 || !again.CheckedAt.Equal(out.CheckedAt) {
		t.Fatalf("again %+v hits %d err %v", again, hits.Load(), err)
	}
	// The cache file is 0600 and survives a restart.
	fi, err := os.Stat(filepath.Join(home, "exit-info.json"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("exit-info.json mode %v err %v", fi.Mode(), err)
	}
	s2 := exitInfoService(t, home, srv.URL)
	s2.regions.put("hk", api.Region{Country: "US", IP: "203.0.113.7", CheckedAt: time.Now().UTC()})
	if _, err := s2.ExitInfo(context.Background(), "hk", false); err != nil || hits.Load() != 1 {
		t.Fatalf("after restart hits %d err %v", hits.Load(), err)
	}
	// force asks again (the core is off, so the cached exit IP is
	// reclassified rather than re-measured).
	if _, err := s.ExitInfo(context.Background(), "hk", true); err != nil || hits.Load() != 2 {
		t.Fatalf("forced hits %d err %v", hits.Load(), err)
	}
}

// The direct exit is asked in one request; an unknown node is an
// error; a node with no measured exit while the core is off answers
// unknown with the reason, not a guess.
func TestExitInfoDirectAndUnknown(t *testing.T) {
	var hits atomic.Int32
	srv := ipQueryServer(t, map[string]string{
		"caller": `{"ip":"198.51.100.9","isp":{"org":"Example Telecom"},"location":{"country_code":"CN","city":"Shenzhen"},"risk":{"risk_score":3}}`,
	}, &hits)
	s := exitInfoService(t, t.TempDir(), srv.URL)

	for _, name := range []string{"", "DIRECT"} {
		out, err := s.ExitInfo(context.Background(), name, false)
		if err != nil {
			t.Fatal(err)
		}
		if out.IP != "198.51.100.9" || out.Type != api.ExitHome || out.Quality != api.ExitQualityGood ||
			out.Via != api.ExitViaDirect || out.Country != "CN" {
			t.Fatalf("direct %q: %+v", name, out)
		}
	}
	if _, err := s.ExitInfo(context.Background(), "nope", false); err == nil {
		t.Fatal("unknown node accepted")
	} else if ae, ok := err.(*api.Error); !ok || ae.Code != api.CodeNotFound {
		t.Fatalf("unknown node error %v", err)
	}
	out, err := s.ExitInfo(context.Background(), "hk", false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Type != api.ExitUnknown || out.Quality != api.ExitQualityUnknown || out.Error == "" || out.IP != "" {
		t.Fatalf("unmeasured node: %+v", out)
	}
}

// When ipquery fails, what the regions cache knows is kept and the
// type stays unknown.
func TestExitInfoIPQueryFailureKeepsKnown(t *testing.T) {
	var hits atomic.Int32
	srv := ipQueryServer(t, map[string]string{}, &hits) // every IP 404s
	s := exitInfoService(t, t.TempDir(), srv.URL)
	s.regions.put("hk", api.Region{Country: "JP", City: "Tokyo", Org: "AS123 Example", IP: "203.0.113.8", CheckedAt: time.Now().UTC()})

	out, err := s.ExitInfo(context.Background(), "hk", false)
	if err != nil {
		t.Fatal(err)
	}
	if out.IP != "203.0.113.8" || out.Country != "JP" || out.City != "Tokyo" || out.Org != "AS123 Example" ||
		out.Type != api.ExitUnknown || out.Quality != api.ExitQualityUnknown || out.Error == "" {
		t.Fatalf("out %+v", out)
	}
	// A failed direct ask is unknown too, with the reason.
	out, err = s.ExitInfo(context.Background(), "", false)
	if err != nil || out.Type != api.ExitUnknown || out.Error == "" || out.Via != api.ExitViaDirect {
		t.Fatalf("direct %+v err %v", out, err)
	}
}

// The HTTP shape the app reads: every contract field present, error
// absent on success, core_bytes absent for a built-in core.
func TestExitInfoAndMemoryHTTPShape(t *testing.T) {
	var hits atomic.Int32
	srv := ipQueryServer(t, map[string]string{
		"caller": `{"ip":"198.51.100.9","isp":{"org":"Example Telecom"},"location":{"country_code":"CN","city":"Shenzhen"},"risk":{}}`,
	}, &hits)
	s := exitInfoService(t, t.TempDir(), srv.URL)
	h := InProcessHandler(s)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/exit-info?node=DIRECT&force=1", nil))
	if rec.Code != 200 {
		t.Fatalf("exit-info: %d %s", rec.Code, rec.Body)
	}
	var exit map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &exit); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"ip", "country", "city", "org", "type", "quality", "via", "checked_at"} {
		if _, ok := exit[k]; !ok {
			t.Errorf("exit-info missing %q: %s", k, rec.Body)
		}
	}
	if _, ok := exit["error"]; ok {
		t.Errorf("exit-info carries error on success: %s", rec.Body)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/memory", nil))
	if rec.Code != 200 {
		t.Fatalf("memory: %d %s", rec.Code, rec.Body)
	}
	var mem map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &mem); err != nil {
		t.Fatal(err)
	}
	if app, _ := mem["app_bytes"].(float64); app <= 0 {
		t.Errorf("app_bytes %v", mem["app_bytes"])
	}
	if mem["core_builtin"] != true || mem["core_name"] != profile.CoreSingBox {
		t.Errorf("memory %+v", mem)
	}
	if _, ok := mem["core_bytes"]; ok {
		t.Errorf("built-in core carries core_bytes: %s", rec.Body)
	}
}

// An external core's process is measured by pid; while it is off (or
// unmeasurable) core_bytes is absent but core_builtin stays false.
type pidCore struct {
	nopCore
	pid int
}

func (c pidCore) Running() bool   { return c.pid > 0 }
func (c pidCore) ProcessPID() int { return c.pid }

func TestMemoryExternalCore(t *testing.T) {
	s, err := New(Config{Home: t.TempDir(), Core: pidCore{pid: os.Getpid()}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.prof.Core = profile.CoreXray
	s.mu.Unlock()

	out := s.Memory()
	if out.CoreBuiltin || out.CoreName != profile.CoreXray || out.AppBytes <= 0 {
		t.Fatalf("memory %+v", out)
	}
	if _, ok := processRSS(os.Getpid()); ok {
		if out.CoreBytes == nil || *out.CoreBytes <= 0 {
			t.Fatalf("core_bytes missing: %+v", out)
		}
	}

	// Core off: no pid, no core_bytes.
	s2, err := New(Config{Home: t.TempDir(), Core: pidCore{}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	s2.mu.Lock()
	s2.prof.Core = profile.CoreConcord
	s2.mu.Unlock()
	out = s2.Memory()
	if out.CoreBuiltin || out.CoreName != profile.CoreConcord || out.CoreBytes != nil {
		t.Fatalf("memory off %+v", out)
	}
}
