package api

import "time"

// TraceRequest is POST /v1/trace: follow one host through DNS, the
// rules, the outbound group and the node, and (while Linker runs) open
// it through the local proxy with segment timings. Host may be a domain,
// an IP, or a URL; Port defaults to 443 (80 for an http:// URL).
type TraceRequest struct {
	Host string `json:"host"`
	Port int    `json:"port,omitempty"`
}

// TraceResult is the link diagnosis for one host. Fields that could not
// be measured are absent, never guessed: while the core is off only the
// rule explanation and the DNS plan are filled in.
type TraceResult struct {
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	Scheme    string    `json:"scheme"` // https or http, what was probed
	CheckedAt time.Time `json:"checked_at"`
	Running   bool      `json:"running"`
	Mode      string    `json:"mode"`
	Core      string    `json:"core"`
	// Listen is the local proxy address apps use (host:port).
	Listen      string `json:"listen,omitempty"`
	SystemProxy bool   `json:"system_proxy,omitempty"`
	TUN         bool   `json:"tun,omitempty"`

	// DNS is the DNS plan for Host (absent for an IP literal), with the
	// live answer while the core runs. DNSMS is how long asking took.
	DNS   *DNSQueryResult `json:"dns,omitempty"`
	DNSMS *int            `json:"dns_ms,omitempty"`

	// Rule is the matching rule line (empty in global/direct mode),
	// Policy what it names, Chain policy -> ... -> Node.
	Rule      string   `json:"rule,omitempty"`
	Policy    string   `json:"policy,omitempty"`
	Chain     []string `json:"chain,omitempty"`
	Node      string   `json:"node,omitempty"` // final node, DIRECT or REJECT
	Uncertain bool     `json:"uncertain,omitempty"`
	// Via: proxy, direct or reject (what Node means for the traffic).
	Via string `json:"via"`
	// NodeType is the node's protocol (shadowsocks, vless, ...).
	NodeType string `json:"node_type,omitempty"`
	// NodeDelayMS is the node's last measured latency, when known.
	NodeDelayMS *int `json:"node_delay_ms,omitempty"`
	// Exit is where Node's traffic was last measured to exit.
	Exit *Region `json:"exit,omitempty"`

	// Probe is the live HTTPS request through the local proxy, absent
	// while the core is off or the route rejects the host.
	Probe *TraceProbe `json:"probe,omitempty"`
	// Verdict: ok (answered), blocked (a rule rejects it), unreachable
	// (the probe failed), off (the core is off; plan only).
	Verdict string `json:"verdict"`
	// DNSLeakRisk: the route proxies the host but DNS is answered
	// locally (direct/final resolver), so the name is visible to the
	// local network. Nil when it cannot be told.
	DNSLeakRisk *bool `json:"dns_leak_risk,omitempty"`

	// Failures include failed probes (including this one) and core-reported
	// failures in the last 15 minutes, grouped by host and route, newest first.
	Failures []TraceFailure `json:"failures"`
}

// TraceProbe is one live request's segment timings (httptrace). A
// segment that did not happen (no TLS on http, DNS done by the proxy)
// is absent.
type TraceProbe struct {
	OK        bool   `json:"ok"`
	Status    int    `json:"status,omitempty"`
	TotalMS   int    `json:"total_ms"`
	ConnectMS *int   `json:"connect_ms,omitempty"` // to the proxy connection being ready
	TLSMS     *int   `json:"tls_ms,omitempty"`
	TTFBMS    *int   `json:"ttfb_ms,omitempty"` // request sent to first byte
	Error     string `json:"error,omitempty"`
}

// TraceFailure is one host's recent failures, with the one-click fix
// the UI offers: "proxy" (was direct and failed: route it through the
// line), "direct" (was proxied and failed: try direct) or "allow"
// (a rule rejected it: let it through the line).
type TraceFailure struct {
	Host      string    `json:"host"`
	Via       string    `json:"via"` // direct, proxy or reject
	Error     string    `json:"error,omitempty"`
	ErrorCode string    `json:"error_code,omitempty"`
	Count     int       `json:"count"`
	Last      time.Time `json:"last"`
	Fix       string    `json:"fix"`
}
