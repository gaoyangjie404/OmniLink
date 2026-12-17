package compile

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/chenhg5/linker/internal/node"
	"github.com/chenhg5/linker/internal/profile"
)

// Xray compiles a profile into native Xray JSON. The adapter
// removes the private omnilink metadata before loading the config.
func Xray(r *profile.Resolved, opt Options) (*Result, error) {
	if err := r.CheckNetwork(); err != nil {
		return nil, err
	}
	if Mobile(opt.Platform) || r.GatewayOn() || opt.LANGateway != nil {
		return nil, fmt.Errorf("Xray does not support mobile or LAN gateway mode; use sing-box")
	}
	if r.TUN {
		if opt.Platform != PlatformLinux || !opt.XrayTUN {
			return nil, fmt.Errorf("Xray enhanced mode requires the Linux Xray helper; use local proxy mode or switch to sing-box")
		}
		if err := checkXrayTUN(r); err != nil {
			return nil, err
		}
	}
	if r.IPv6Off() || (r.TUN && opt.TUNIPv4Only) {
		return nil, fmt.Errorf("Xray does not yet support OmniLink's IPv4-only mode; use sing-box")
	}
	c := &xrayCompiler{r: r, opt: opt, res: &Result{}, tags: map[string]string{}, groups: map[string]bool{}, inbounds: []obj{}, routes: []obj{}}
	c.addTag(profile.PolicyReject)
	c.addTag(profile.PolicyDirect)
	for _, n := range r.Nodes {
		c.addTag(n.Name)
	}
	for _, g := range r.Groups {
		c.addTag(g.Name)
		c.groups[g.Name] = true
	}
	return c.run()
}

const xrayTUNDNS = "omnilink-tun-dns"

var xrayTUNNetworks = []netip.Prefix{
	netip.MustParsePrefix("172.31.255.0/30"),
	netip.MustParsePrefix("fdfe:dcba:9876::/126"),
}

func xrayTUNUsableIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !slices.ContainsFunc(xrayTUNNetworks, func(p netip.Prefix) bool { return p.Contains(ip) })
}

func checkXrayTUN(r *profile.Resolved) error {
	switch {
	case r.TUNPreserveTailscale:
		return fmt.Errorf("Xray enhanced mode cannot preserve Tailscale routes; use sing-box")
	case r.TUNStrictRoute == nil || *r.TUNStrictRoute:
		// Native split-default routes leave more specific underlay routes in
		// place; they cannot honor OmniLink's strict routing setting.
		return fmt.Errorf("Xray enhanced mode requires tun_strict_route: false; use sing-box for strict routing")
	case r.TUNStack != "":
		return fmt.Errorf("Xray enhanced mode uses its native stack; remove tun_stack or use sing-box")
	case r.TUNMTU != 0 && (r.TUNMTU < 1280 || r.TUNMTU > 9000):
		return fmt.Errorf("Xray enhanced mode supports an MTU from 1280 to 9000")
	case r.UsesFakeIP() || len(r.FakeIPFilter) != 0:
		return fmt.Errorf("Xray enhanced mode requires fake_ip: false and no fake_ip_filter; use sing-box for Fake IP")
	case len(r.DNS.Remote) == 0:
		return fmt.Errorf("Xray enhanced mode requires an IP-literal upstream DNS server")
	}
	return nil
}

func (c *xrayCompiler) addTUNRoute() {
	// Redirect TUN DNS into Xray's routed DNS client. The helper manages the
	// OS resolver separately; the Xray process must not run resolvectl.
	c.routes = append(c.routes, obj{"type": "field", "inboundTag": []string{TagTUNIn}, "port": 53, "outboundTag": xrayTUNDNS})
	c.res.RuleOrigin = append(c.res.RuleOrigin, -1)
	c.res.RuleLayer = append(c.res.RuleLayer, "")
}

// xrayGroup is launcher metadata, not part of upstream Xray JSON.
type xrayGroup struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Members  []string `json:"members"`
	Selected string   `json:"selected"`
	Now      string   `json:"now,omitempty"`
	Strategy string   `json:"strategy,omitempty"`
}

type xrayListener struct {
	tag, kind string
	port      int
}
type xrayCompiler struct {
	r                    *profile.Resolved
	opt                  Options
	res                  *Result
	tags                 map[string]string
	groups               map[string]bool
	inbounds             []obj
	listeners            []xrayListener
	routes               []obj
	resolveIP, noResolve bool
}

// Xray selects outbounds by prefix. Unique fixed-width tags keep a
// selection such as HK from also matching HK2.
func (c *xrayCompiler) addTag(name string) { c.tags[name] = fmt.Sprintf("ol-%016x", len(c.tags)) }
func (c *xrayCompiler) warn(format string, args ...any) {
	c.res.Warnings = append(c.res.Warnings, fmt.Sprintf(format, args...))
}
func (c *xrayCompiler) addRoute(fields obj, policy string, origin int, layer string) error {
	tag, ok := c.tags[policy]
	if !ok {
		return fmt.Errorf("Xray cannot route to unknown policy %q", policy)
	}
	fields["type"] = "field"
	if c.groups[policy] {
		fields["balancerTag"] = policy
	} else {
		fields["outboundTag"] = tag
	}
	c.routes = append(c.routes, fields)
	c.res.RuleOrigin = append(c.res.RuleOrigin, origin)
	c.res.RuleLayer = append(c.res.RuleLayer, layer)
	return nil
}

func (c *xrayCompiler) run() (*Result, error) {
	r := c.r
	// Native unmatched traffic uses the first outbound. Fail closed.
	out := []obj{{"tag": c.tags[profile.PolicyReject], "protocol": "blackhole"}, {"tag": c.tags[profile.PolicyDirect], "protocol": "freedom"}}
	if r.TUN {
		c.warn("Xray enhanced mode is not strict: more-specific underlay routes bypass the tunnel and domain rules require a recognizable hostname")
		out = append(out, obj{"tag": xrayTUNDNS, "protocol": "dns"})
		c.addTUNRoute()
	}
	for _, n := range r.Nodes {
		entry, why := xrayOutbound(n)
		if why != "" {
			entry = obj{"protocol": "blackhole"}
			c.warn("Xray node %q: %s; traffic to it is rejected", n.Name, why)
		} else {
			if r.TUN {
				ip, err := netip.ParseAddr(n.Server)
				if err != nil || !xrayTUNUsableIP(ip) {
					return nil, fmt.Errorf("Xray enhanced mode needs a reachable IP-literal endpoint for node %q to prevent a DNS/bootstrap loop; keep the hostname in its TLS server name if needed", n.Name)
				}
			}
		}
		if via := r.Chains[n.Name]; why == "" && via != "" {
			tag, ok := c.tags[via]
			if !ok || c.groups[via] {
				return nil, fmt.Errorf("Xray node %q: chained outbounds need an explicit line, not a policy group", n.Name)
			}
			entry["proxySettings"] = obj{"tag": tag, "transportLayer": true}
		}
		entry["tag"] = c.tags[n.Name]
		out = append(out, entry)
	}
	balancers := make([]obj, 0, len(r.Groups))
	states := make([]xrayGroup, 0, len(r.Groups))
	var observed []string
	var probeURL, interval string
	// With fallbackTag set, even Xray's manual/random balancers
	// require an observatory feature. A sentinel probes no endpoints.
	needObservatory := len(r.Groups) > 0
	for _, g := range r.Groups {
		members := append([]string{}, g.Members...)
		selection := c.opt.Selected[g.Name]
		if !slices.Contains(members, selection) {
			selection = ""
			if len(members) > 0 {
				selection = members[0]
			}
		}
		fallback := c.tags[profile.PolicyReject]
		// Native config requires a non-empty selector. This sentinel matches
		// no outbound; selection starts at fallback and can be overridden.
		selectors := []string{"omnilink-select-no-outbounds"}
		strategy := "random"
		switch g.Type {
		case profile.GroupSelect:
			if selection != "" {
				fallback = c.tags[selection]
			}
		case profile.GroupURLTest, profile.GroupSmart, profile.GroupFallback, profile.GroupLoadBalance:
			strategy = "leastPing"
			if g.Type == profile.GroupLoadBalance {
				strategy = "roundRobin"
				if g.Strategy == profile.StrategyConsistentHashing {
					c.warn("Xray group %q: consistent hashing is unavailable; using round-robin", g.Name)
				}
			} else if g.Type != profile.GroupURLTest {
				c.warn("Xray group %q: %s is unavailable; using lowest observed latency", g.Name, g.Type)
			}
			if g.Pick == profile.PickSpeed || g.Tolerance > 0 {
				c.warn("Xray group %q: download-speed selection and switch tolerance are unavailable", g.Name)
			}
			if len(members) > 0 {
				selectors = selectors[:0]
				groupURL := firstNonEmpty(g.URL, r.TestURL, profile.DefaultTestURL)
				groupInterval := firstNonEmpty(g.Interval, "300s")
				if probeURL == "" {
					probeURL, interval = groupURL, groupInterval
				} else if probeURL != groupURL || interval != groupInterval {
					c.warn("Xray group %q: Xray uses one observatory URL and interval for all groups", g.Name)
				}
				for _, member := range members {
					tag, ok := c.tags[member]
					if !ok {
						return nil, fmt.Errorf("Xray group %q has unknown member %q", g.Name, member)
					}
					selectors = append(selectors, tag)
					if c.groups[member] {
						if strategy == "leastPing" {
							return nil, fmt.Errorf("Xray latency group %q cannot probe nested group %q; use explicit lines", g.Name, member)
						}
					} else if member != profile.PolicyReject {
						observed = append(observed, tag)
					}
				}
			}
			selection = ""
		default:
			return nil, fmt.Errorf("Xray group %q has unsupported type %q", g.Name, g.Type)
		}
		states = append(states, xrayGroup{Name: g.Name, Type: g.Type, Members: members, Strategy: g.Strategy, Selected: selection, Now: selection})
		balancers = append(balancers, obj{"tag": g.Name, "selector": selectors, "strategy": obj{"type": strategy}, "fallbackTag": fallback})
		// Group aliases re-dispatch into a private inbound tag. They allow a
		// manual parent group to select a nested group without flattening it.
		tag := c.tags[g.Name]
		in := "omnilink-loop-" + tag
		out = append(out, obj{"tag": tag, "protocol": "loopback", "settings": obj{"inboundTag": in}})
		if err := c.addRoute(obj{"inboundTag": []string{in}}, g.Name, -1, ""); err != nil {
			return nil, err
		}
	}
	dns, err := c.dns()
	if err != nil {
		return nil, err
	}
	if err := c.compileListeners(); err != nil {
		return nil, err
	}
	if err := c.compileRules(); err != nil {
		return nil, err
	}
	if c.noResolve && c.resolveIP {
		return nil, fmt.Errorf("Xray cannot mix IP rules with and without no-resolve; use one DNS resolution policy or switch cores")
	}
	ds := "AsIs"
	if c.resolveIP {
		ds = "IPOnDemand"
	}
	level := logLevel(c.opt.LogLevel)
	switch level {
	case "silent":
		level = "none"
	case "trace":
		level = "debug"
	}
	c.res.Config = obj{"log": obj{"loglevel": level}, "inbounds": c.inbounds, "outbounds": out,
		"routing": obj{"domainStrategy": ds, "rules": c.routes, "balancers": balancers},
		"stats":   obj{}, "policy": obj{"system": obj{"statsInboundUplink": true, "statsInboundDownlink": true}},
		"omnilink": obj{"groups": states, "tags": c.tags}, "dns": dns}
	if needObservatory {
		if len(observed) == 0 {
			observed = []string{"omnilink-observatory-no-outbounds"}
		}
		probeURL = firstNonEmpty(probeURL, r.TestURL, profile.DefaultTestURL)
		interval = firstNonEmpty(interval, "300s")
		slices.Sort(observed)
		c.res.Config["observatory"] = obj{"subjectSelector": slices.Compact(observed), "probeURL": probeURL, "probeInterval": interval, "enableConcurrency": false}
	}
	return c.res, nil
}

func xrayOutbound(n node.Node) (obj, string) {
	if n.MissingCredentials {
		return nil, "credentials are missing"
	}
	if n.Plugin != "" || n.ShadowTLS != nil || n.UDPOverTCP || n.GlobalPadding || n.AuthenticatedLength {
		return nil, "the configured plugin or protocol option is not supported"
	}
	e := obj{"protocol": n.Type}
	server := obj{"address": n.Server, "port": n.Port}
	switch n.Type {
	case node.TypeVLESS:
		e["settings"] = obj{"address": n.Server, "port": n.Port, "id": n.UUID, "encryption": "none", "flow": n.Flow}
	case node.TypeVMess:
		if n.AlterID != 0 {
			return nil, "legacy VMess alter ID is not supported"
		}
		e["settings"] = obj{"address": n.Server, "port": n.Port, "id": n.UUID, "security": firstNonEmpty(n.Security, "auto")}
	case node.TypeShadowsocks:
		server["method"], server["password"] = n.Method, n.Password
		e["settings"] = obj{"servers": []obj{server}}
	case node.TypeTrojan:
		server["password"] = n.Password
		e["settings"] = obj{"servers": []obj{server}}
	case node.TypeSOCKS, node.TypeHTTP:
		if n.Username != "" || n.Password != "" {
			server["users"] = []obj{{"user": n.Username, "pass": n.Password}}
		}
		e["settings"] = obj{"servers": []obj{server}}
	default:
		return nil, fmt.Sprintf("protocol %s is not supported", n.Type)
	}
	stream, why := xrayStream(n)
	if why != "" {
		return nil, why
	}
	if len(stream) > 0 {
		e["streamSettings"] = stream
	}
	return e, ""
}

func xrayStream(n node.Node) (obj, string) {
	stream := obj{}
	if t := n.Transport; t != nil {
		settings := obj{}
		if t.Path != "" {
			settings["path"] = t.Path
		}
		if t.Host != "" {
			settings["host"] = t.Host
		}
		if len(t.Headers) > 0 {
			settings["headers"] = t.Headers
		}
		switch t.Type {
		case "", "tcp":
			if len(settings) != 0 {
				return nil, "raw TCP header overrides are not supported"
			}
			stream["network"] = "raw"
		case "ws":
			if t.MaxEarlyData > 0 {
				if !strings.EqualFold(t.EarlyDataHeader, "Sec-WebSocket-Protocol") {
					return nil, "the configured WebSocket early-data encoding is not supported"
				}
				u, err := url.Parse(firstNonEmpty(t.Path, "/"))
				if err != nil {
					return nil, "invalid WebSocket path"
				}
				q := u.Query()
				q.Set("ed", strconv.Itoa(t.MaxEarlyData))
				u.RawQuery = q.Encode()
				settings["path"] = u.String()
			}
			stream["network"], stream["wsSettings"] = "ws", settings
		case "grpc":
			if len(t.Headers) > 0 {
				return nil, "custom gRPC headers are not supported"
			}
			stream["network"], stream["grpcSettings"] = "grpc", obj{"serviceName": t.ServiceName, "authority": t.Host}
		case "httpupgrade":
			stream["network"], stream["httpupgradeSettings"] = "httpupgrade", settings
		case "xhttp", "splithttp":
			if n.Type != node.TypeVLESS {
				return nil, "XHTTP is supported only for VLESS"
			}
			if t.Mode != "" {
				settings["mode"] = t.Mode
			}
			stream["network"], stream["xhttpSettings"] = "xhttp", settings
		default:
			return nil, fmt.Sprintf("transport %s is not supported", t.Type)
		}
	}
	if t := n.TLS; t != nil && t.Enabled {
		if t.ECH != nil && t.ECH.Enabled {
			return nil, "the configured ECH mode is not supported"
		}
		if t.Reality != nil {
			if t.Insecure || len(t.ALPN) > 0 {
				return nil, "REALITY with certificate bypass or explicit ALPN is not supported"
			}
			stream["security"] = "reality"
			stream["realitySettings"] = obj{"serverName": t.SNI, "fingerprint": firstNonEmpty(t.Fingerprint, "chrome"),
				"publicKey": t.Reality.PublicKey, "shortId": t.Reality.ShortID}
		} else {
			opts := obj{"serverName": t.SNI, "allowInsecure": t.Insecure}
			if len(t.ALPN) > 0 {
				opts["alpn"] = t.ALPN
			}
			if t.Fingerprint != "" {
				opts["fingerprint"] = t.Fingerprint
			}
			stream["security"], stream["tlsSettings"] = "tls", opts
		}
	}
	return stream, ""
}

func (c *xrayCompiler) dns() (obj, error) {
	r := c.r
	if len(r.DNS.Hosts) > 0 || len(r.DNS.Policy) > 0 || slices.ContainsFunc(r.DNS.Direct, func(host string) bool { return host != "system" }) {
		return nil, fmt.Errorf("Xray cannot preserve custom hosts, DNS policies, or non-system direct DNS; use sing-box to retain those settings")
	}
	servers := append([]string{}, r.DNS.Remote...)
	if len(servers) == 0 {
		servers = append(servers, "localhost")
	}
	for _, addr := range servers {
		if r.TUN {
			if ip, err := netip.ParseAddr(addr); err == nil && xrayTUNUsableIP(ip) {
				continue
			}
			u, err := url.Parse(addr)
			if err != nil {
				return nil, fmt.Errorf("Xray enhanced mode requires non-loopback IP-literal DNS upstreams")
			}
			ip, err := netip.ParseAddr(u.Hostname())
			if err != nil || !xrayTUNUsableIP(ip) {
				return nil, fmt.Errorf("Xray enhanced mode requires non-loopback IP-literal DNS upstreams")
			}
		}
		if addr == "localhost" {
			continue
		}
		u, err := url.Parse(addr)
		if err != nil || (u.Scheme != "https" && u.Scheme != "tcp" && u.Scheme != "udp") || u.Hostname() == "" {
			return nil, fmt.Errorf("Xray cannot preserve a configured remote DNS transport; use HTTPS, TCP, or UDP DNS")
		}
	}
	tag := "omnilink-dns"
	policy := profile.PolicyDirect
	switch r.Mode {
	case profile.ModeGlobal:
		policy = r.GlobalPolicy()
	case profile.ModeRule:
		for _, rule := range r.Rules {
			if rule.Type == profile.RuleMatch {
				policy = rule.Policy
				break
			}
		}
	}
	if err := c.addRoute(obj{"inboundTag": []string{tag}}, policy, -1, ""); err != nil {
		return nil, err
	}
	return obj{"tag": tag, "servers": servers}, nil
}

func (c *xrayCompiler) compileListeners() error {
	r := c.r
	for _, in := range []struct{ tag, kind, addr string }{{TagMixedIn, profile.ListenerMixed, r.Listen}, {TagSOCKSIn, profile.ListenerSOCKS, r.SOCKSListen}, {TagHTTPIn, profile.ListenerHTTP, r.HTTPListen}} {
		if in.addr != "" {
			if err := c.listener(in.tag, in.kind, in.addr, nil, true); err != nil {
				return err
			}
		}
	}
	seen := map[string]bool{}
	var browserUsers []profile.ListenerUser
	collect := func(table []profile.Rule) {
		for _, rule := range table {
			rule.Walk(func(r profile.Rule) {
				name := r.Value
				if r.Type == profile.RuleInboundUser && !seen[name] {
					seen[name] = true
					// As with the other cores, the browser-only loopback listener
					// uses the username as its routing key.
					browserUsers = append(browserUsers, profile.ListenerUser{Username: name, Password: name})
				}
			})
		}
	}
	collect(r.Rules)
	for _, in := range r.Listeners {
		collect(r.SubRules[in.Rules])
	}
	if len(browserUsers) > 0 {
		_, port, err := splitListen(firstNonEmpty(r.BrowserListen, profile.DefaultBrowserListen))
		if err != nil {
			return err
		}
		if err := c.listener(TagBrowserIn, profile.ListenerMixed, net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), browserUsers, false); err != nil {
			return err
		}
	}
	for _, in := range r.Listeners {
		if err := c.listener(profile.ListenerTag(in.Name), in.Type, in.Listen, in.Users, false); err != nil {
			return err
		}
	}
	if r.TUN {
		mtu := r.TUNMTU
		if mtu == 0 {
			mtu = 1500
		}
		c.inbounds = append(c.inbounds, obj{
			"tag": TagTUNIn, "protocol": "tun",
			"settings": obj{
				"name": "omnilink-xray", "mtu": mtu,
				"gateway":                []string{"172.31.255.1/30", "fdfe:dcba:9876::1/126"},
				"autoSystemRoutingTable": []string{"0.0.0.0/1", "128.0.0.0/1", "::/1", "8000::/1"},
				"autoOutboundsInterface": "auto",
			},
			"sniffing": obj{"enabled": true, "destOverride": []string{"http", "tls", "quic"}, "routeOnly": true},
		})
		c.listeners = append(c.listeners, xrayListener{tag: TagTUNIn, kind: "tun"})
	}
	if len(c.inbounds) == 0 {
		return fmt.Errorf("Xray requires at least one local listener")
	}
	return nil
}

func (c *xrayCompiler) listener(tag, kind, addr string, users []profile.ListenerUser, basic bool) error {
	host, port, err := splitListen(addr)
	if err != nil {
		return err
	}
	if host == "" || host == "localhost" {
		host = "127.0.0.1"
	}
	if basic && c.r.AllowLAN {
		host = "0.0.0.0"
	}
	if basic && !c.r.AllowLAN {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return fmt.Errorf("Xray listener %q must be loopback unless allow_lan is enabled", tag)
		}
	}
	proto := "socks" // Xray's SOCKS inbound also accepts HTTP.
	settings := obj{"udp": false}
	switch kind {
	case profile.ListenerHTTP:
		proto, settings = "http", obj{}
	case profile.ListenerSOCKS:
		return fmt.Errorf("Xray listener %q cannot enforce SOCKS-only access; use a mixed port or switch cores", tag)
	}
	if len(users) > 0 {
		accounts := make([]obj, 0, len(users))
		for _, u := range users {
			accounts = append(accounts, obj{"user": u.Username, "pass": u.Password})
		}
		settings["accounts"] = accounts
		if proto == "socks" {
			settings["auth"] = "password"
		}
	}
	c.inbounds = append(c.inbounds, obj{"tag": tag, "listen": host, "port": port, "protocol": proto, "settings": settings})
	c.listeners = append(c.listeners, xrayListener{tag, kind, port})
	return nil
}

func (c *xrayCompiler) compileRules() error {
	r := c.r
	allTags := c.findListeners(func(xrayListener) bool { return true })
	switch r.Mode {
	case profile.ModeDirect:
		return c.addRoute(obj{"inboundTag": allTags}, profile.PolicyDirect, -1, "")
	case profile.ModeGlobal:
		return c.addRoute(obj{"inboundTag": allTags}, r.GlobalPolicy(), -1, "")
	}
	for _, l := range r.Listeners {
		tag := profile.ListenerTag(l.Name)
		if l.Rules != "" {
			for _, rule := range r.SubRules[l.Rules] {
				if err := c.compileRule(rule, []string{tag}, -1, LayerSubRulePrefix+l.Rules); err != nil {
					return fmt.Errorf("Xray listener %q: %w", l.Name, err)
				}
			}
		} else if l.Policy != "" {
			if err := c.addRoute(obj{"inboundTag": []string{tag}}, l.Policy, -1, ""); err != nil {
				return err
			}
		}
	}
	for i, rule := range r.Rules {
		if err := c.compileRule(rule, allTags, i, ""); err != nil {
			return fmt.Errorf("Xray rule %d: %w", i+1, err)
		}
	}
	return c.addRoute(obj{"inboundTag": allTags}, profile.PolicyDirect, -1, "")
}

func (c *xrayCompiler) findListeners(keep func(xrayListener) bool) []string {
	var tags []string
	for _, l := range c.listeners {
		if keep(l) {
			tags = append(tags, l.tag)
		}
	}
	return tags
}

func (c *xrayCompiler) compileRule(rule profile.Rule, allowed []string, origin int, layer string) error {
	fields := obj{"inboundTag": allowed}
	useListen := func(keep func(xrayListener) bool) {
		fields["inboundTag"] = c.findListeners(func(l xrayListener) bool { return slices.Contains(allowed, l.tag) && keep(l) })
	}
	switch rule.Type {
	case profile.RuleMatch:
	case profile.RuleDomain:
		fields["domain"] = []string{"full:" + rule.Value}
	case profile.RuleDomainSuffix:
		fields["domain"] = []string{"domain:" + rule.Value}
	case profile.RuleDomainKeyword:
		fields["domain"] = []string{"regexp:" + regexp.QuoteMeta(rule.Value)}
	case profile.RuleDomainRegex:
		fields["domain"] = []string{"regexp:" + rule.Value}
	case profile.RuleGeoSite:
		fields["domain"] = []string{"geosite:" + rule.Value}
	case profile.RuleGeoIP, profile.RuleIPCIDR:
		match := rule.Value
		if rule.Type == profile.RuleGeoIP {
			match = "geoip:" + match
		}
		fields["ip"] = []string{match}
		if rule.NoResolve {
			c.noResolve = true
		} else {
			c.resolveIP = true
		}
	case profile.RuleDstPort:
		fields["port"] = rule.Value
	case profile.RuleNetwork:
		fields["network"] = rule.Value
	case profile.RuleInboundUser:
		// Xray interprets a user beginning with regexp: as a pattern.
		// Quote and anchor every username to preserve OmniLink's literal match.
		fields["user"] = []string{"regexp:^" + regexp.QuoteMeta(rule.Value) + "$"}
	case profile.RuleInboundName:
		useListen(func(l xrayListener) bool { return l.tag == profile.ListenerTag(rule.Value) })
	case profile.RuleInboundType:
		useListen(func(l xrayListener) bool { return l.kind == rule.Value })
	case profile.RuleInboundPort:
		lo, hi, _ := strings.Cut(rule.Value, "-")
		a, err := strconv.Atoi(lo)
		if err != nil {
			return fmt.Errorf("invalid inbound port")
		}
		b := a
		if hi != "" {
			b, err = strconv.Atoi(hi)
			if err != nil {
				return fmt.Errorf("invalid inbound port range")
			}
		}
		useListen(func(l xrayListener) bool { return l.port >= a && l.port <= b })
	default:
		// The worker relay does not preserve source socket or process
		// identity. Ignoring those rules could bypass a block.
		return fmt.Errorf("rule type %s is unsupported by Xray in OmniLink; use sing-box to retain this rule", rule.Type)
	}
	if len(fields["inboundTag"].([]string)) == 0 {
		return nil
	}
	return c.addRoute(fields, rule.Policy, origin, layer)
}
