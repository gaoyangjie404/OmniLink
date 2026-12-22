package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/profile"
)

// Exit classification asks ipquery what kind of network an exit IP is
// on: a home line, a mobile carrier, or a datacenter (an airport node,
// or a VPS when reached directly). Only the exit IP itself is sent.
// ipquery needs no key; FlClash uses the same service.
const DefaultIPQueryURL = "https://api.ipquery.io"

// exitInfoTTL is how long a classification is trusted.
const exitInfoTTL = 24 * time.Hour

// ipQueryRisk is the part of ipquery's answer the classification uses.
type ipQueryRisk struct {
	IsMobile     bool `json:"is_mobile,omitempty"`
	IsVPN        bool `json:"is_vpn,omitempty"`
	IsTor        bool `json:"is_tor,omitempty"`
	IsProxy      bool `json:"is_proxy,omitempty"`
	IsDatacenter bool `json:"is_datacenter,omitempty"`
	RiskScore    int  `json:"risk_score,omitempty"`
}

// exitClass is one classified exit IP, as cached in exit-info.json.
// The type/quality pair is derived from Risk and the via at answer
// time: the same datacenter IP is an "airport" through a node and a
// plain "datacenter" reached directly.
type exitClass struct {
	IP        string      `json:"ip"`
	Country   string      `json:"country,omitempty"`
	City      string      `json:"city,omitempty"`
	Org       string      `json:"org,omitempty"`
	Risk      ipQueryRisk `json:"risk"`
	CheckedAt time.Time   `json:"checked_at"`
}

// classifyExit turns ipquery's risk flags into the type/quality pair
// the app shows. A flagged exit (proxy, VPN, Tor, or a high risk
// score) is "bad" whatever network it sits on; a datacenter exit is
// "mid"; a home or mobile line is "good".
func classifyExit(r ipQueryRisk, via string) (typ, quality string) {
	switch {
	case r.IsMobile:
		typ = api.ExitMobile
	case r.IsDatacenter && via == api.ExitViaNode:
		typ = api.ExitAirport
	case r.IsDatacenter:
		typ = api.ExitDatacenter
	default:
		typ = api.ExitHome
	}
	switch {
	case r.IsProxy || r.IsVPN || r.IsTor || r.RiskScore >= 70:
		quality = api.ExitQualityBad
	case r.IsDatacenter:
		quality = api.ExitQualityMid
	default:
		quality = api.ExitQualityGood
	}
	return typ, quality
}

// parseIPQuery reads one ipquery answer:
// {"ip", "isp": {"asn", "org", "isp"}, "location": {"country_code",
// "city"}, "risk": {...}}. An answer without a readable IP is not a
// classification.
func parseIPQuery(body []byte) (exitClass, error) {
	var j struct {
		IP  string `json:"ip"`
		ISP struct {
			Org string `json:"org"`
			ISP string `json:"isp"`
		} `json:"isp"`
		Location struct {
			CountryCode string `json:"country_code"`
			City        string `json:"city"`
		} `json:"location"`
		Risk ipQueryRisk `json:"risk"`
	}
	if err := json.Unmarshal(body, &j); err != nil {
		return exitClass{}, err
	}
	if net.ParseIP(j.IP) == nil {
		return exitClass{}, fmt.Errorf("no IP in answer")
	}
	org := j.ISP.Org
	if org == "" {
		org = j.ISP.ISP
	}
	return exitClass{
		IP: j.IP, Country: strings.ToUpper(j.Location.CountryCode),
		City: j.Location.City, Org: org, Risk: j.Risk,
	}, nil
}

// exitInfoCache keeps classifications by exit IP, in memory and in
// exit-info.json (0600) beside regions.json.
type exitInfoCache struct {
	mu   sync.Mutex
	path string
	m    map[string]exitClass // by IP
}

func (c *exitInfoCache) load(path string) {
	c.path = path
	c.m = map[string]exitClass{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &c.m)
	}
}

// fresh returns the cached classification for ip when it is younger
// than exitInfoTTL.
func (c *exitInfoCache) fresh(ip string, now time.Time) (exitClass, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[ip]
	return e, ok && now.Sub(e.CheckedAt) < exitInfoTTL
}

func (c *exitInfoCache) put(e exitClass) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]exitClass{}
	}
	c.m[e.IP] = e
	if c.path == "" {
		return
	}
	b, _ := json.MarshalIndent(c.m, "", "  ")
	_ = os.MkdirAll(filepath.Dir(c.path), 0o700)
	_ = os.WriteFile(c.path, b, 0o600)
}

// SetIPQueryURL points exit classification at another endpoint (tests).
func (s *Service) SetIPQueryURL(u string) { s.ipQueryURL.Store(u) }

// ExitInfo is GET /v1/exit-info: the classification of a node's exit
// (node names one), or of this computer's own direct exit (node empty
// or DIRECT). force re-measures instead of answering from the caches.
// Only an unknown node name is an error; anything that could not be
// measured comes back unknown with Error set (see api.ExitInfo).
func (s *Service) ExitInfo(ctx context.Context, node string, force bool) (api.ExitInfo, error) {
	if node == "" || node == profile.PolicyDirect {
		return s.directExitInfo(ctx, force), nil
	}
	// The node must exist, running core or not.
	s.mu.Lock()
	r, err := s.resolve(s.prof)
	s.mu.Unlock()
	if err != nil {
		return api.ExitInfo{}, errorf(api.CodeInvalid, "", "%v", err)
	}
	found := false
	for _, n := range r.Nodes {
		if n.Name == node {
			found = true
			break
		}
	}
	if !found {
		return api.ExitInfo{}, errorf(api.CodeNotFound, "node names: linker node list", "no node %q", node)
	}

	out := api.ExitInfo{
		Type: api.ExitUnknown, Quality: api.ExitQualityUnknown,
		Via: api.ExitViaNode, CheckedAt: time.Now().UTC(),
	}
	// The exit IP comes from the regions cache when it has one; a
	// missing one (or force) is measured through the node. While the
	// core is off a cached IP can still be classified; without one
	// there is nothing to classify.
	reg := s.Regions()[node]
	var locateErr error
	if force || reg.IP == "" {
		if s.activeCore().Running() {
			var located map[string]api.Region
			if located, locateErr = s.LocateNodes(ctx, []string{node}, force); locateErr == nil {
				reg = located[node]
			}
		} else if reg.IP == "" {
			out.Error = "Linker is off and this node's exit is not measured yet; turn Linker on first"
			return out, nil
		}
	}
	if reg.IP == "" {
		out.Country, out.City, out.Org = reg.Country, reg.City, reg.Org
		out.Error = reg.Error
		if out.Error == "" && locateErr != nil {
			out.Error = shortError(locateErr)
		}
		if out.Error == "" {
			out.Error = "this node's exit could not be measured"
		}
		return out, nil
	}
	return s.classifyIP(ctx, reg.IP, api.ExitViaNode, force, reg), nil
}

// directExitInfo classifies this computer's own exit: one ipquery
// request with no IP in the path answers for the caller. The request
// goes direct (no system proxy), so the answer is the real direct
// exit even while OmniLink's system proxy is on. A fresh cached
// classification cannot be reused here without asking first — the
// exit IP is what the request itself reveals — so the cache only
// saves the second request a node lookup would make; force is
// accepted for symmetry and changes nothing.
func (s *Service) directExitInfo(ctx context.Context, force bool) api.ExitInfo {
	out := api.ExitInfo{
		Type: api.ExitUnknown, Quality: api.ExitQualityUnknown,
		Via: api.ExitViaDirect, CheckedAt: time.Now().UTC(),
	}
	class, err := s.fetchIPQuery(ctx, "")
	if err != nil {
		out.Error = shortError(err)
		return out
	}
	class.CheckedAt = time.Now().UTC()
	s.exitInfo.put(class)
	return exitInfoOf(class, api.ExitViaDirect)
}

// classifyIP answers for a known exit IP: from the classification
// cache when fresh (unless force), else from ipquery. reg carries
// what the regions cache already knows, kept when ipquery fails.
func (s *Service) classifyIP(ctx context.Context, ip, via string, force bool, reg api.Region) api.ExitInfo {
	if !force {
		if class, ok := s.exitInfo.fresh(ip, time.Now()); ok {
			return exitInfoOf(class, via)
		}
	}
	class, err := s.fetchIPQuery(ctx, ip)
	if err != nil {
		// Keep what is already known; the type stays unknown rather
		// than guessed.
		return api.ExitInfo{
			IP: ip, Country: reg.Country, City: reg.City, Org: reg.Org,
			Type: api.ExitUnknown, Quality: api.ExitQualityUnknown,
			Via: via, CheckedAt: time.Now().UTC(), Error: shortError(err),
		}
	}
	class.CheckedAt = time.Now().UTC()
	s.exitInfo.put(class)
	return exitInfoOf(class, via)
}

// exitInfoOf renders one classification for a via.
func exitInfoOf(class exitClass, via string) api.ExitInfo {
	typ, quality := classifyExit(class.Risk, via)
	return api.ExitInfo{
		IP: class.IP, Country: class.Country, City: class.City, Org: class.Org,
		Type: typ, Quality: quality, Via: via, CheckedAt: class.CheckedAt,
	}
}

// fetchIPQuery asks ipquery about ip (empty: the caller's own exit).
// The client never uses the system proxy from the environment: the
// classification must not travel through the very line it judges,
// and the direct answer must be the direct exit.
func (s *Service) fetchIPQuery(ctx context.Context, ip string) (exitClass, error) {
	base := strings.TrimSuffix(s.ipQueryURL.Load().(string), "/")
	u := base + "/?format=json"
	if ip != "" {
		u = base + "/" + url.PathEscape(ip)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return exitClass{}, err
	}
	req.Header.Set("Accept", "application/json")
	client := &http.Client{
		Timeout:   8 * time.Second,
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
	}
	resp, err := client.Do(req)
	if err != nil {
		return exitClass{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return exitClass{}, fmt.Errorf("ipquery answered HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return exitClass{}, err
	}
	return parseIPQuery(body)
}
