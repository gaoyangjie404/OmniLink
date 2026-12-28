package daemon

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
	"github.com/chenhg5/linker/internal/route"
)

// Trace is POST /v1/trace: the link diagnosis for one host. It explains
// the route offline, asks the DNS plan (and the live core, while it
// runs), then opens the host through the local proxy with segment
// timings, and aggregates the last 15 minutes of failed connections.
// Anything that cannot be measured stays absent.
func (s *Service) Trace(ctx context.Context, req api.TraceRequest) (*api.TraceResult, error) {
	host, port, scheme, err := parseTraceHost(req)
	if err != nil {
		return nil, err
	}
	running := s.activeCore().Running()
	out := &api.TraceResult{
		Host: host, Port: port, Scheme: scheme, CheckedAt: time.Now().UTC(),
		Running: running,
	}
	s.mu.Lock()
	out.Mode, out.Core = s.prof.Mode, s.prof.CoreName()
	out.TUN = s.prof.TUN
	if sp := s.systemProxyStatus(); sp != nil {
		out.SystemProxy = sp.Enabled
	}
	if h, p, err := s.listenHostPort(); err == nil {
		out.Listen = net.JoinHostPort(h, strconv.Itoa(p))
	}
	s.mu.Unlock()

	// The route, explained offline (no traffic sent).
	ex, err := s.Explain(ctx, api.ExplainRequest{Request: route.Request{Host: host, Port: port, Protocol: scheme}})
	if err != nil {
		return nil, err
	}
	out.Rule, out.Policy, out.Chain, out.Node = ex.Rule, ex.Policy, ex.Chain, ex.Node
	out.Uncertain = len(ex.Uncertain) > 0
	switch ex.Node {
	case profile.PolicyDirect:
		out.Via = api.ViaDirect
	case profile.PolicyReject:
		out.Via = api.ViaReject
	default:
		out.Via = api.ViaProxy
	}
	if out.Via == api.ViaProxy {
		s.mu.Lock()
		if r, err := s.resolve(s.prof); err == nil {
			for _, n := range r.Nodes {
				if n.Name == ex.Node {
					out.NodeType = n.Type
					break
				}
			}
		}
		s.mu.Unlock()
		if d, ok := s.Delays().Delays[ex.Node]; ok && d.Error == "" && d.MS > 0 {
			ms := d.MS
			out.NodeDelayMS = &ms
		}
		if reg, ok := s.Regions()[ex.Node]; ok && (reg.IP != "" || reg.Country != "") {
			r := reg
			out.Exit = &r
		}
	}

	// DNS: the plan, and the live answer while the core runs. An IP
	// literal needs no DNS step.
	if _, isIP := netip.ParseAddr(host); isIP != nil {
		start := time.Now()
		if dns, err := s.DNSQuery(ctx, api.DNSQuery{Name: host}); err == nil {
			out.DNS = dns
			ms := int(time.Since(start).Milliseconds())
			out.DNSMS = &ms
		}
	}
	if out.Via == api.ViaProxy && out.DNS != nil {
		leak := dnsLeakRisk(out.DNS)
		out.DNSLeakRisk = &leak
	}

	switch {
	case !running:
		out.Verdict = "off"
	case out.Via == api.ViaReject:
		out.Verdict = "blocked"
	default:
		start := time.Now().UTC()
		probe, sourcePort := s.traceProbe(ctx, scheme, host, port)
		out.Probe = probe
		if out.Probe.OK {
			out.Verdict = "ok"
		} else {
			out.Verdict = "unreachable"
			if ctx.Err() == nil {
				s.reqs.recordProbeFailure(api.Request{Via: out.Via, Connection: core.Connection{
					Host: host, DestPort: strconv.Itoa(port), SourcePort: sourcePort,
					Start: start, End: time.Now().UTC(), Error: probeFailureText(probe),
				}})
			}
		}
	}
	out.Failures = s.traceFailures()
	return out, nil
}

// dnsLeakRisk: the traffic is proxied, but the name is answered by a
// local (direct/final) resolver, so the local network sees it. Fake IP
// and remote resolvers keep the name on the line.
func dnsLeakRisk(d *api.DNSQueryResult) bool {
	if d.FakeIP {
		return false
	}
	switch d.Step {
	case route.DNSStepFakeIP, route.DNSStepHosts, route.DNSStepAlias:
		return false
	case route.DNSStepDirect, route.DNSStepLocal, route.DNSStepIPCheck:
		return true
	case route.DNSStepFinal:
		return d.Server != "remote"
	default: // a dns.policy server: its address decides, unknown here
		return false
	}
}

// parseTraceHost accepts a domain, an IP, host:port or a URL.
func parseTraceHost(req api.TraceRequest) (host string, port int, scheme string, err error) {
	raw := strings.TrimSpace(req.Host)
	scheme = "https"
	if raw == "" {
		return "", 0, "", errorf(api.CodeBadRequest, "give a domain or IP, e.g. chatgpt.com", "host is required")
	}
	if strings.Contains(raw, "://") {
		u, e := url.Parse(raw)
		if e != nil || u.Hostname() == "" {
			return "", 0, "", errorf(api.CodeBadRequest, "give a domain or IP, e.g. chatgpt.com", "cannot read %q", req.Host)
		}
		scheme = strings.ToLower(u.Scheme)
		if scheme != "https" && scheme != "http" {
			return "", 0, "", errorf(api.CodeBadRequest, "http or https only", "scheme %q", u.Scheme)
		}
		host = u.Hostname()
		if p := u.Port(); p != "" {
			port, _ = strconv.Atoi(p)
		}
	} else {
		host = strings.TrimSuffix(raw, ".")
		if h, p, e := net.SplitHostPort(host); e == nil {
			host = h
			port, _ = strconv.Atoi(p)
		}
		host = strings.Trim(host, "[]")
	}
	if req.Port != 0 {
		port = req.Port
	}
	if port == 0 {
		port = 443
		if scheme == "http" {
			port = 80
		}
	}
	if port < 1 || port > 65535 {
		return "", 0, "", errorf(api.CodeBadRequest, "port must be 1-65535", "port %d", port)
	}
	if host == "" || strings.ContainsAny(host, " /\\") {
		return "", 0, "", errorf(api.CodeBadRequest, "give a domain or IP, e.g. chatgpt.com", "cannot read %q", req.Host)
	}
	return strings.ToLower(host), port, scheme, nil
}

// traceProbe opens scheme://host:port/ through the local proxy and
// times the segments httptrace can see. DNS is done by the proxy, so
// there is no DNS segment here (Trace measures the DNS step itself).
func (s *Service) traceProbe(ctx context.Context, scheme, host string, port int) (*api.TraceProbe, string) {
	probe := &api.TraceProbe{}
	s.mu.Lock()
	proxyHost, proxyPort, err := s.listenHostPort()
	s.mu.Unlock()
	if err != nil {
		probe.Error = err.Error()
		return probe, ""
	}
	proxy := &url.URL{Scheme: "http", Host: net.JoinHostPort(proxyHost, strconv.Itoa(proxyPort))}
	// Capture the socket even when CONNECT or TLS fails before GotConn.
	var mu sync.Mutex
	var sourcePort string
	transport := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err == nil {
			mu.Lock()
			_, sourcePort, _ = net.SplitHostPort(conn.LocalAddr().String())
			mu.Unlock()
		}
		return conn, err
	}
	client := &http.Client{
		Timeout:   8 * time.Second,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	target := fmt.Sprintf("%s://%s/", scheme, net.JoinHostPort(host, strconv.Itoa(port)))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		probe.Error = shortError(err)
		return probe, ""
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 Linker-trace")
	var start, gotConn, tlsStart, tlsDone, wrote, firstByte time.Time
	stamp := func(dst *time.Time) {
		mu.Lock()
		*dst = time.Now()
		mu.Unlock()
	}
	trace := &httptrace.ClientTrace{
		GotConn:              func(httptrace.GotConnInfo) { stamp(&gotConn) },
		TLSHandshakeStart:    func() { stamp(&tlsStart) },
		TLSHandshakeDone:     func(tls.ConnectionState, error) { stamp(&tlsDone) },
		WroteRequest:         func(httptrace.WroteRequestInfo) { stamp(&wrote) },
		GotFirstResponseByte: func() { stamp(&firstByte) },
	}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	start = time.Now()
	resp, err := client.Do(req)
	probe.TotalMS = int(time.Since(start).Milliseconds())
	if err != nil {
		probe.Error = shortError(err)
	} else {
		_, _ = io.CopyN(io.Discard, resp.Body, 4096)
		resp.Body.Close()
		probe.Status = resp.StatusCode
		probe.OK = resp.StatusCode < 500
		if !probe.OK {
			probe.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
	}
	ms := func(a, b time.Time) *int {
		if a.IsZero() || b.IsZero() || b.Before(a) {
			return nil
		}
		v := int(b.Sub(a).Milliseconds())
		return &v
	}
	mu.Lock()
	defer mu.Unlock()
	probe.ConnectMS = ms(start, gotConn)
	probe.TLSMS = ms(tlsStart, tlsDone)
	ttfbFrom := wrote
	if ttfbFrom.IsZero() {
		ttfbFrom = gotConn
	}
	probe.TTFBMS = ms(ttfbFrom, firstByte)
	return probe, sourcePort
}

const traceWindow = 15 * time.Minute

// Keep raw proxy response text and certificate details out of later diagnoses.
func probeFailureText(p *api.TraceProbe) string {
	if p.Status != 0 {
		return fmt.Sprintf("HTTP %d", p.Status)
	}
	switch p.Error {
	case "timeout", "refused", "dns", "Bad Gateway", "Service Unavailable", "Gateway Timeout":
		return p.Error
	}
	switch delayReason(p.Error) {
	case api.ReasonDelayTLS:
		return core.ConnFailureText("", core.ReasonConnTLS)
	case api.ReasonDelayClosed:
		return core.ConnFailureText("", core.ReasonConnClosed)
	}
	return core.ConnFailureText("", core.ReasonConnFailed)
}

func (l *requestLog) recordProbeFailure(r api.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.probes = append(l.probes, r)
	if len(l.probes) > requestLimit {
		l.probes = slices.Delete(l.probes, 0, len(l.probes)-requestLimit)
	}
}

// traceFailures aggregates the failed connections of the last 15
// minutes by host, newest first, at most eight.
func (s *Service) traceFailures() []api.TraceFailure {
	list, _ := s.Requests(url.Values{"state": {"failed"}, "limit": {strconv.Itoa(requestLimit)}})
	cutoff := time.Now().Add(-traceWindow)
	s.reqs.mu.Lock()
	s.reqs.probes = slices.DeleteFunc(s.reqs.probes, func(p api.Request) bool { return p.End.Before(cutoff) })
	probes := slices.Clone(s.reqs.probes)
	s.reqs.mu.Unlock()

	// Some cores report a failed handshake later, others never report it.
	// Match the socket and time, not just the host (other apps may be active).
	byPort := make(map[string][]api.Request)
	for _, r := range list.Requests {
		if r.SourcePort != "" {
			byPort[r.SourcePort] = append(byPort[r.SourcePort], r)
		}
	}
	for _, p := range probes {
		if slices.ContainsFunc(byPort[p.SourcePort], func(r api.Request) bool {
			return (r.DestPort == "" || r.DestPort == p.DestPort) &&
				(strings.EqualFold(r.Host, p.Host) || r.DestIP == p.Host) &&
				!r.Start.Before(p.Start.Add(-time.Second)) && !r.Start.After(p.End.Add(time.Second))
		}) {
			continue
		}
		list.Requests = append(list.Requests, p)
	}
	type key struct{ host, via string }
	byKey := map[key]*api.TraceFailure{}
	var order []key
	for _, r := range list.Requests {
		when := r.End
		if when.IsZero() {
			when = r.Start
		}
		if when.Before(cutoff) {
			continue
		}
		host := r.Host
		if host == "" {
			host = r.DestIP
		}
		if host == "" {
			continue
		}
		k := key{host, r.Via}
		f, ok := byKey[k]
		if !ok {
			f = &api.TraceFailure{Host: host, Via: r.Via, Error: r.Error, ErrorCode: r.ErrorCode, Last: when}
			switch r.Via {
			case api.ViaReject:
				f.Fix = "allow"
			case api.ViaProxy:
				f.Fix = "direct"
			default:
				f.Fix = "proxy"
			}
			byKey[k] = f
			order = append(order, k)
		}
		f.Count += max(r.Count, 1)
		if when.After(f.Last) {
			f.Last = when
			f.Error, f.ErrorCode = r.Error, r.ErrorCode
		}
	}
	out := make([]api.TraceFailure, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Last.After(out[j].Last) })
	if len(out) > 8 {
		out = out[:8]
	}
	if out == nil {
		out = []api.TraceFailure{}
	}
	return out
}
