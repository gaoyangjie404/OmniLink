package compile

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/chenhg5/linker/internal/node"
	"github.com/chenhg5/linker/internal/profile"
	"gopkg.in/yaml.v3"
)

// YAML returns the config as YAML (the mihomo compiler's output form).
func (r *Result) YAML() []byte {
	b, _ := yaml.Marshal(r.Config)
	return b
}

// Mihomo compiles r into a mihomo (Clash.Meta) YAML configuration. The
// shape mirrors SingBox: Result.Config holds the document and
// Result.Warnings notes every construct that had to be approximated or
// dropped, so nothing is lost silently.
//
// Constructs mihomo cannot express the Linker way:
//   - smart groups become url-test groups (mihomo has no scored pick);
//   - listener sub-rule tables and SUB-RULE rules are flattened where a
//     listener names one policy, otherwise warned about and skipped;
//   - IN-USER rules become mihomo IN-USER rules on the browser listener
//     (mihomo matches the proxy username the same way);
//   - rule sets are handed to mihomo as rule-providers; a set Linker has
//     no local copy of is fetched by mihomo from its URL.
func Mihomo(r *profile.Resolved, opt Options) (*Result, error) {
	return clash(r, opt, false)
}

// Concord compiles r into a Clash YAML configuration for the external
// Concord engine. Concord reads the same profile shape as mihomo; the
// differences are smart groups (native, not downgraded to url-test),
// GEOIP data (mmdb via geox-url, not geodata-mode), an explicit
// dns.fallback-filter (Concord's default is the opposite of mihomo's)
// and TUN, which the trial core does not run: the daemon strips it and
// this compiler leaves the section out with a warning if asked.
func Concord(r *profile.Resolved, opt Options) (*Result, error) {
	return clash(r, opt, true)
}

func clash(r *profile.Resolved, opt Options, concord bool) (*Result, error) {
	if err := r.CheckNetwork(); err != nil {
		return nil, err
	}
	c := &mihomoCompiler{r: r, opt: opt, res: &Result{}, warned: map[string]bool{}, concord: concord}
	return c.run()
}

type mihomoCompiler struct {
	// concord selects the Concord variant of the Clash output.
	concord bool
	r       *profile.Resolved
	opt     Options
	res     *Result
	warned  map[string]bool
	// providers are the rule-providers the rules reference, by name.
	providers map[string]any
	// geoUsed: a GEOIP/GEOSITE rule appeared, so mihomo needs its
	// geo databases.
	geoUsed bool
	// subRules is the compiled sub_rules tables, if any.
	subRules obj
}

func (c *mihomoCompiler) warn(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	if c.warned[msg] {
		return
	}
	c.warned[msg] = true
	c.res.Warnings = append(c.res.Warnings, msg)
}

// coreName names the target core in warnings.
func (c *mihomoCompiler) coreName() string {
	if c.concord {
		return "Concord"
	}
	return "mihomo"
}

func (c *mihomoCompiler) run() (*Result, error) {
	r := c.r
	if Mobile(c.opt.Platform) {
		return nil, fmt.Errorf("the %s core does not run inside the phone apps; use the sing-box core there", c.coreName())
	}
	if r.GatewayOn() {
		c.warn("gateway mode is not supported by the %s core yet; LAN gateway inbounds were left out", c.coreName())
	}
	if c.opt.LANGateway != nil {
		c.warn("the desktop LAN gateway is not supported by the %s core yet; it was left out", c.coreName())
	}
	if r.TUNPreserveTailscale {
		c.warn("tun_preserve_tailscale has no %s equivalent; tailnet ranges are not bypassed", c.coreName())
	}

	proxies := []any{}
	for _, n := range r.Nodes {
		if n.MissingCredentials {
			// Like the sing-box compiler: a node without credentials
			// connects nowhere and no placeholder is sent to its server.
			proxies = append(proxies, obj{"name": n.Name, "type": "reject"})
			c.warn("node %q has no credentials on this computer; it rejects traffic until they are given again", n.Name)
			continue
		}
		p, err := node.ToClash(n)
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", n.Name, err)
		}
		if via := r.Chains[n.Name]; via != "" {
			p["dialer-proxy"] = via
		}
		proxies = append(proxies, p)
	}

	groups := []any{}
	for _, g := range r.Groups {
		groups = append(groups, c.group(g))
	}

	rules, err := c.rules()
	if err != nil {
		return nil, err
	}

	cfg := obj{
		"mode":      r.Mode,
		"log-level": logLevel(c.opt.LogLevel),
		"ipv6":      !r.IPv6Off(),
		"proxies":   proxies,
	}
	if len(groups) > 0 {
		cfg["proxy-groups"] = groups
	}
	if len(rules) > 0 {
		cfg["rules"] = rules
	}
	if len(c.providers) > 0 {
		cfg["rule-providers"] = c.providers
	}
	if len(c.subRules) > 0 {
		cfg["sub-rules"] = c.subRules
	}
	if c.geoUsed && c.concord {
		// Concord reads GEOIP from an mmdb (geoip.metadb) and GEOSITE
		// from GeoSite.dat in its home directory, downloading them
		// from geox-url when missing; geodata-mode is ignored there.
		// The URLs are the MetaCubeX defaults Concord itself uses.
		cfg["geox-url"] = obj{
			"mmdb":    "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb",
			"geosite": "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geosite.dat",
			"asn":     "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/GeoLite2-ASN.mmdb",
		}
		cfg["geo-auto-update"] = false
	} else if c.geoUsed {
		// GEOIP/GEOSITE rules need mihomo's geo databases. The daemon
		// owns downloading them (banner + settings row), so compiling
		// stays silent instead of warning on every core switch.
		cfg["geodata-mode"] = true
		cfg["geo-auto-update"] = false
	}

	if err := c.listeners(cfg); err != nil {
		return nil, err
	}
	cfg["dns"] = c.dns()
	if r.TUN && c.concord {
		// The trial Concord core runs as an ordinary user process and
		// never creates a TUN device; enhanced mode stays off under it
		// (the app says so and disables the switch).
		c.warn("enhanced mode (TUN) is not available with the Concord core yet; it runs in normal proxy mode")
	} else if r.TUN {
		cfg["tun"] = c.tun()
	}
	if c.opt.Controller != "" {
		cfg["external-controller"] = c.opt.Controller
		if c.opt.Secret != "" {
			cfg["secret"] = c.opt.Secret
		}
	}
	// Keep group selections across restarts the way the profile asks;
	// the daemon also reselects after start.
	cfg["profile"] = obj{"store-selected": true, "store-fake-ip": r.UsesFakeIP()}
	c.res.Config = cfg
	return c.res, nil
}

func logLevel(level string) string {
	switch level {
	case "trace", "debug", "info", "warning", "error", "silent":
		return level
	case "warn":
		return "warning"
	case "":
		return "warning"
	default:
		return "warning"
	}
}

// group compiles one policy group. mihomo has select, url-test, fallback
// and load-balance natively; smart is approximated with url-test.
func (c *mihomoCompiler) group(g profile.ResolvedGroup) obj {
	if len(g.Use) > 0 && len(g.Proxies) == 0 && len(g.Members) == 1 && g.Members[0] == profile.PolicyReject {
		c.warn("group %q has no downloaded subscription nodes; rejects traffic until subscriptions are updated", g.Name)
	}
	o := obj{"name": g.Name, "proxies": g.Members}
	interval := 300 // seconds; mihomo's health-check interval unit
	if g.Interval != "" {
		if d, err := time.ParseDuration(g.Interval); err == nil && d > 0 {
			interval = int(d.Seconds())
			if interval < 1 {
				interval = 1
			}
		}
	}
	health := func() {
		o["url"] = firstNonEmpty(g.URL, c.r.TestURL)
		o["interval"] = interval
		if g.Tolerance > 0 {
			o["tolerance"] = g.Tolerance
		}
	}
	switch g.Type {
	case profile.GroupSelect:
		o["type"] = "select"
	case profile.GroupLoadBalance:
		o["type"] = "load-balance"
		// mihomo strategies: round-robin, consistent-hashing, sticky-sessions.
		o["strategy"] = firstNonEmpty(g.Strategy, profile.StrategyRoundRobin)
		health()
	case profile.GroupFallback:
		o["type"] = "fallback"
		health()
	case profile.GroupSmart:
		if c.concord {
			// Concord has native smart groups; no downgrade needed.
			o["type"] = "smart"
			health()
			break
		}
		o["type"] = "url-test"
		health()
		c.warn("group %q: smart groups are a Linker feature; the mihomo core runs it as url-test (fastest by latency)", g.Name)
	default: // url-test
		o["type"] = "url-test"
		health()
	}
	return o
}

// listeners writes the inbound ports: the main mixed port, the extra
// SOCKS/HTTP ports, the browser port (when IN-USER rules exist) and the
// profile's extra listeners.
func (c *mihomoCompiler) listeners(cfg obj) error {
	r := c.r
	host, port, err := splitListen(r.Listen)
	if err != nil {
		return err
	}
	cfg["mixed-port"] = port
	cfg["allow-lan"] = r.AllowLAN
	if !r.AllowLAN && host != "" && host != "127.0.0.1" && host != "localhost" {
		cfg["bind-address"] = host
	}
	if r.AllowLAN {
		cfg["bind-address"] = "*"
	}
	for _, x := range []struct{ setting, addr, key string }{
		{"socks_listen", r.SOCKSListen, "socks-port"},
		{"http_listen", r.HTTPListen, "port"},
	} {
		if x.addr == "" {
			continue
		}
		h, p, err := splitListen(x.addr)
		if err != nil {
			return fmt.Errorf("%s: %w", x.setting, err)
		}
		if h != "" && h != "127.0.0.1" && h != "localhost" && !r.AllowLAN {
			c.warn("%s %s: %s binds extra ports by allow-lan, not per port; the host part is ignored", x.setting, x.addr, c.coreName())
		}
		cfg[x.key] = p
	}

	// Extra listeners and the browser port need mihomo's listeners list,
	// which can also carry per-listener proxy auth and a fixed policy.
	var extra []any
	users := c.inUsers()
	if len(users) > 0 {
		bh, bp, err := splitListen(r.BrowserListen)
		if err != nil {
			return err
		}
		_ = bh
		auth := make([]string, 0, len(users))
		for _, u := range users {
			// Local-only inbound: the username is the routing key, not a
			// secret (same as the sing-box compiler).
			auth = append(auth, u+":"+u)
		}
		extra = append(extra, obj{"name": "browser-in", "type": "mixed", "port": bp, "listen": "127.0.0.1", "users": auth})
	}
	for _, l := range r.Listeners {
		h, p, err := splitListen(l.Listen)
		if err != nil {
			return fmt.Errorf("listener %q: %w", l.Name, err)
		}
		entry := obj{"name": l.Name, "type": l.Type, "port": p}
		if h != "" {
			entry["listen"] = h
		}
		if len(l.Users) > 0 {
			auth := make([]string, 0, len(l.Users))
			for _, u := range l.Users {
				auth = append(auth, u.Username+":"+u.Password)
			}
			entry["users"] = auth
		}
		if l.Policy != "" {
			entry["proxy"] = l.Policy
		}
		if l.Rules != "" {
			// mihomo has sub-rules too: the table is compiled into the
			// top-level sub-rules map by rules().
			entry["rule"] = l.Rules
		}
		extra = append(extra, entry)
	}
	if len(extra) > 0 {
		cfg["listeners"] = extra
	}
	return nil
}

// inUsers collects the IN-USER usernames the rules route by.
func (c *mihomoCompiler) inUsers() []string {
	seen := map[string]bool{}
	var users []string
	for _, rule := range c.everyRule() {
		rule.Walk(func(rule profile.Rule) {
			if rule.Type == profile.RuleInboundUser && !seen[rule.Value] {
				seen[rule.Value] = true
				users = append(users, rule.Value)
			}
		})
	}
	return users
}

func (c *mihomoCompiler) tun() obj {
	r := c.r
	stack := r.TUNStack
	switch stack {
	case "", profile.TUNStackMixed:
		stack = "mixed"
	case "system", "gvisor":
	default:
		c.warn("tun_stack %q has no mihomo equivalent; using mixed", stack)
		stack = "mixed"
	}
	tun := obj{
		"enable":                true,
		"stack":                 stack,
		"auto-route":            true,
		"auto-detect-interface": true,
		"dns-hijack":            []string{"any:53"},
	}
	if r.TUNMTU != 0 {
		tun["mtu"] = r.TUNMTU
	}
	if r.TUNStrictRoute != nil && !*r.TUNStrictRoute {
		c.warn("strict routing is off: mihomo has no strict-route switch, so its TUN routing stays strict")
	}
	return tun
}

// dns compiles the profile's DNS settings into mihomo's dns section.
func (c *mihomoCompiler) dns() obj {
	r := c.r
	direct := mihomoDNSServers(r.DNS.Direct, true)
	remote := mihomoDNSServers(r.DNS.Remote, false)
	if len(remote) == 0 {
		remote = []string{"https://1.1.1.1/dns-query"}
	}
	if len(direct) == 0 {
		direct = []string{"system"}
	}
	d := obj{
		"enable":                  true,
		"ipv6":                    !r.IPv6Off(),
		"nameserver":              remote,
		"proxy-server-nameserver": direct,
		"direct-nameserver":       direct,
	}
	if r.UsesFakeIP() {
		d["enhanced-mode"] = "fake-ip"
		d["fake-ip-range"] = FakeIPv4
		if len(r.FakeIPFilter) > 0 {
			filter := make([]string, 0, len(r.FakeIPFilter))
			for _, f := range r.FakeIPFilter {
				switch {
				case strings.HasPrefix(f, "geosite:"):
					filter = append(filter, "geosite:"+strings.ToUpper(strings.TrimPrefix(f, "geosite:")))
					c.geoUsed = true
				case strings.HasPrefix(f, "rule-set:"):
					c.warn("fake_ip_filter %q: %s cannot exempt a rule set from fake IPs; it was left out", f, c.coreName())
				default:
					filter = append(filter, f)
				}
			}
			if len(filter) > 0 {
				d["fake-ip-filter"] = filter
			}
		}
	} else {
		d["enhanced-mode"] = "redir-host"
	}
	if len(r.DNS.Hosts) > 0 {
		hosts := obj{}
		for name, values := range r.DNS.Hosts {
			if len(values) == 1 {
				hosts[name] = values[0]
			} else {
				hosts[name] = []string(values)
			}
		}
		d["hosts"] = hosts
	}
	if len(r.DNS.Policy) > 0 {
		policy := obj{}
		for _, p := range r.DNS.Policy {
			server := p.Server
			switch server {
			case profile.DNSServerDirect:
				server = direct[0]
			case profile.DNSServerRemote:
				server = remote[0]
			default:
				server = mihomoDNSServer(server)
			}
			kind, value := p.SplitMatch()
			switch kind {
			case profile.DNSMatchGeoSite:
				policy["geosite:"+strings.ToUpper(value)] = server
				c.geoUsed = true
			case profile.DNSMatchRuleSet:
				policy["rule-set:"+value] = server
				c.provider(value)
			default: // suffix and wildcard are mihomo nameserver-policy keys as-is
				policy[p.Match] = server
			}
		}
		d["nameserver-policy"] = policy
	}
	if c.concord {
		// mihomo defaults fallback-filter to geoip CN; Concord
		// defaults it off. Write mihomo's default out so both cores
		// filter fallback answers the same way (an override that
		// adds fallback servers then behaves alike on either core).
		d["fallback-filter"] = obj{"geoip": true, "geoip-code": "CN"}
	}
	return d
}

// dnsServers maps profile resolver addresses to mihomo's syntax:
// "system" stays, plain IPs and udp:// become bare addresses, the rest
// (https, tls, quic, h3, tcp) pass through.
func mihomoDNSServers(addrs []string, allowSystem bool) []string {
	out := make([]string, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, mihomoDNSServer(a))
	}
	return out
}

func mihomoDNSServer(a string) string {
	a = strings.TrimSpace(a)
	if a == "system" || a == "local" {
		return "system"
	}
	if rest, ok := strings.CutPrefix(a, "udp://"); ok {
		return rest
	}
	return a
}

// provider registers a rule-provider for a profile rule set and returns
// its name. A local copy Linker downloaded is preferred; otherwise
// mihomo fetches the URL itself.
func (c *mihomoCompiler) provider(name string) string {
	if c.providers == nil {
		c.providers = map[string]any{}
	}
	if _, ok := c.providers[name]; ok {
		return name
	}
	var set *profile.RuleSet
	for i := range c.r.RuleSets {
		if c.r.RuleSets[i].Name == name {
			set = &c.r.RuleSets[i]
			break
		}
	}
	if set == nil {
		c.warn("rule set %q is not in the profile; the %s core gets an empty provider for it", name, c.coreName())
		c.providers[name] = obj{"type": "inline", "behavior": "classical", "payload": []string{}}
		c.res.Pending = append(c.res.Pending, name)
		return name
	}
	if f, ok := c.opt.RuleSetFiles[name]; ok && f.Path != "" {
		// Linker's converted copy. Its format follows the set's format;
		// only text lists map cleanly onto a mihomo provider.
		if set.Format == profile.RuleSetList || set.Format == "" {
			c.providers[name] = obj{"type": "file", "behavior": "classical", "path": f.Path}
			return name
		}
		c.warn("rule set %q is a sing-box %s set; the %s core cannot read it and fetches the URL as a classical list instead", name, set.Format, c.coreName())
	}
	interval := 86400
	if set.Interval != "" {
		if d, err := time.ParseDuration(set.Interval); err == nil && d > 0 {
			interval = int(d.Seconds())
		}
	}
	c.providers[name] = obj{
		"type": "http", "behavior": "classical", "url": set.URL,
		"path": "./ruleset/" + name + ".yaml", "interval": interval,
	}
	return name
}

// rules compiles the main rule table (and sub-rule tables) into mihomo
// rule lines. Mode global/direct collapse to a single MATCH, like the
// sing-box compiler's route final.
func (c *mihomoCompiler) rules() ([]string, error) {
	r := c.r
	switch r.Mode {
	case profile.ModeDirect:
		return []string{"MATCH,DIRECT"}, nil
	case profile.ModeGlobal:
		return []string{"MATCH," + r.GlobalPolicy()}, nil
	}
	var out []string
	for _, rule := range r.Rules {
		lines, err := c.rule(rule)
		if err != nil {
			return nil, err
		}
		out = append(out, lines...)
	}
	if len(r.SubRules) > 0 {
		sub := obj{}
		for name, table := range r.SubRules {
			var lines []string
			for _, rule := range table {
				ls, err := c.rule(rule)
				if err != nil {
					return nil, err
				}
				lines = append(lines, ls...)
			}
			sub[name] = lines
		}
		c.subRules = sub
	}
	return out, nil
}

// rule compiles one profile rule to zero or more mihomo rule lines.
// Unsupported types are warned about and skipped, never silently.
func (c *mihomoCompiler) rule(rule profile.Rule) ([]string, error) {
	policy := rule.Policy
	line := func(typ, value string) string {
		s := typ + "," + value + "," + policy
		if rule.NoResolve {
			s += ",no-resolve"
		}
		return s
	}
	switch rule.Type {
	case profile.RuleMatch:
		return []string{"MATCH," + policy}, nil
	case profile.RuleDomain, profile.RuleDomainSuffix, profile.RuleDomainKeyword,
		profile.RuleDomainRegex, profile.RuleProcessName, profile.RuleProcessPath,
		profile.RuleSrcIPCIDR, profile.RuleInboundUser:
		return []string{line(rule.Type, rule.Value)}, nil
	case profile.RuleIPCIDR:
		typ := "IP-CIDR"
		if strings.Contains(rule.Value, ":") {
			typ = "IP-CIDR6"
		}
		return []string{line(typ, rule.Value)}, nil
	case profile.RuleGeoIP:
		c.geoUsed = true
		return []string{line("GEOIP", strings.ToUpper(rule.Value))}, nil
	case profile.RuleGeoSite:
		c.geoUsed = true
		return []string{line("GEOSITE", strings.ToUpper(rule.Value))}, nil
	case profile.RuleDstPort:
		return []string{line("DST-PORT", rule.Value)}, nil
	case profile.RuleSrcPort:
		return []string{line("SRC-PORT", rule.Value)}, nil
	case profile.RuleInboundPort:
		return []string{line("IN-PORT", rule.Value)}, nil
	case profile.RuleInboundName:
		return []string{line("IN-NAME", rule.Value)}, nil
	case profile.RuleInboundType:
		// mihomo IN-TYPE values: SOCKS/HTTP/MIXED/TUN (upper case).
		return []string{line("IN-TYPE", strings.ToUpper(rule.Value))}, nil
	case profile.RuleNetwork:
		return []string{line("NETWORK", strings.ToUpper(rule.Value))}, nil
	case profile.RuleIPASN:
		return []string{line("IP-ASN", rule.Value)}, nil
	case profile.RuleRuleSet:
		return []string{line("RULE-SET", c.provider(rule.Value))}, nil
	case profile.RuleSubRule:
		// SUB-RULE,(condition),table is mihomo's own syntax too.
		if len(rule.Conditions) != 1 {
			c.warn("rule %q: SUB-RULE without exactly one condition was skipped for the %s core", rule.Line, c.coreName())
			return nil, nil
		}
		cond, err := c.condition(rule.Conditions[0])
		if err != nil {
			return nil, err
		}
		if cond == "" {
			return nil, nil
		}
		return []string{"SUB-RULE,(" + cond + ")," + rule.Sub}, nil
	case profile.RuleAnd, profile.RuleOr, profile.RuleNot:
		parts := make([]string, 0, len(rule.Conditions))
		for _, cond := range rule.Conditions {
			s, err := c.condition(cond)
			if err != nil {
				return nil, err
			}
			if s == "" {
				c.warn("rule %q was skipped for the %s core: a condition has no %s form", rule.Line, c.coreName(), c.coreName())
				return nil, nil
			}
			parts = append(parts, "("+s+")")
		}
		return []string{rule.Type + ",(" + strings.Join(parts, ",") + ")," + policy}, nil
	case profile.RuleProtocol, profile.RuleSubnet:
		c.warn("rule %q: %s rules have no %s equivalent and were skipped", rule.Line, rule.Type, c.coreName())
		return nil, nil
	default:
		c.warn("rule %q: type %s is not supported by the %s compiler and was skipped", rule.Line, rule.Type, c.coreName())
		return nil, nil
	}
}

// condition compiles a logical rule's condition (no policy part).
func (c *mihomoCompiler) condition(rule profile.Rule) (string, error) {
	// Reuse rule() with a placeholder policy, then strip it back off.
	rule.Policy = "DIRECT"
	lines, err := c.rule(rule)
	if err != nil || len(lines) == 0 {
		return "", err
	}
	s := strings.TrimSuffix(lines[0], ",DIRECT")
	s = strings.TrimSuffix(s, ",no-resolve")
	return s, nil
}

// everyRule is the main rules plus every sub-rule table's rules, for
// scans that only need to know which kinds of rules exist.
func (c *mihomoCompiler) everyRule() []profile.Rule {
	out := append([]profile.Rule(nil), c.r.Rules...)
	names := make([]string, 0, len(c.r.SubRules))
	for name := range c.r.SubRules {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		out = append(out, c.r.SubRules[name]...)
	}
	return out
}
