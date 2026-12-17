package helper

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/http/httpguts"
)

var errXrayPolicy = errors.New("helper: Xray configuration violates the privileged TUN policy")

// Reviewed against the compiler and Xray v26.11.9. Validate exact keys before
// the engine sees anything (including Check): unknown native fields may have
// filesystem, network or process side effects. Errors never contain input data.
func sanitizeXrayConfig(config []byte) ([]byte, error) {
	if !json.Valid(config) {
		return nil, errXrayPolicy
	}
	d := json.NewDecoder(bytes.NewReader(config))
	d.UseNumber()
	raw, err := strictXrayValue(d, 0)
	if err != nil {
		return nil, errXrayPolicy
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, errXrayPolicy
	}
	cfg, ok := raw.(map[string]any)
	if !ok || xrayShape.check(cfg, 0) != nil || !validateXrayTopology(cfg) {
		return nil, errXrayPolicy
	}
	return json.Marshal(cfg)
}

func strictXrayValue(d *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, errXrayPolicy
	}
	v, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch v {
	case json.Delim('{'):
		out := make(map[string]any)
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return nil, err
			}
			k, ok := key.(string)
			if !ok {
				return nil, errXrayPolicy
			}
			if _, exists := out[k]; exists {
				return nil, errXrayPolicy
			}
			out[k], err = strictXrayValue(d, depth+1)
			if err != nil {
				return nil, err
			}
		}
		_, err = d.Token()
		return out, err
	case json.Delim('['):
		out := []any{}
		for d.More() {
			item, err := strictXrayValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, item)
		}
		_, err = d.Token()
		return out, err
	case nil:
		return nil, errXrayPolicy
	case json.Delim('}'), json.Delim(']'):
		return nil, errXrayPolicy
	default:
		// Require canonical decimal input before converting to configShape's
		// numeric representation. No ambiguous number form reaches Xray.
		if n, ok := v.(json.Number); ok {
			f, err := n.Float64()
			if err != nil || n.String() != strconv.FormatFloat(f, 'f', -1, 64) {
				return nil, errXrayPolicy
			}
			return f, nil
		}
		return v, nil
	}
}

var xrayShape = makeXrayShape()

func makeXrayShape() *configShape {
	return configObject("", map[string]*configShape{
		"log":    configObject("loglevel", nil),
		"stats":  configObject("", nil),
		"policy": configObject("", map[string]*configShape{"system": configObject("statsInboundUplink statsInboundDownlink", nil)}),
		"dns":    configObject("tag servers", nil),
		"inbounds": configList(configObject("tag protocol listen port", map[string]*configShape{
			"settings": configObject("name mtu gateway autoSystemRoutingTable autoOutboundsInterface udp auth", map[string]*configShape{"accounts": configList(configObject("user pass", nil))}),
			"sniffing": configObject("enabled destOverride routeOnly", nil),
		})),
		"outbounds": configList(configObject("tag protocol", map[string]*configShape{
			"settings": configObject("address port id encryption flow security inboundTag", map[string]*configShape{
				"servers": configList(configObject("address port method password", map[string]*configShape{"users": configList(configObject("user pass", nil))})),
			}),
			"proxySettings": configObject("tag transportLayer", nil),
			"streamSettings": configObject("network security", map[string]*configShape{
				"wsSettings":          xrayHTTPShape(false),
				"httpupgradeSettings": xrayHTTPShape(false),
				"xhttpSettings":       xrayHTTPShape(true),
				"grpcSettings":        configObject("serviceName authority", nil),
				"tlsSettings":         configObject("serverName fingerprint alpn allowInsecure", nil),
				"realitySettings":     configObject("serverName fingerprint publicKey shortId", nil),
			}),
		})),
		"routing": configObject("domainStrategy", map[string]*configShape{
			"rules":     configList(configObject("type inboundTag outboundTag balancerTag domain ip port network user", nil)),
			"balancers": configList(configObject("tag selector fallbackTag", map[string]*configShape{"strategy": configObject("type", nil)})),
		}),
		"observatory": configObject("subjectSelector probeURL probeInterval enableConcurrency", nil),
		"omnilink": configObject("", map[string]*configShape{
			"tags":   {data: true},
			"groups": configList(configObject("name type members selected now strategy", nil)),
		}),
	})
}

func xrayHTTPShape(mode bool) *configShape {
	keys := "host path"
	if mode {
		keys += " mode"
	}
	return configObject(keys, map[string]*configShape{"headers": {data: true}})
}

const (
	xrayTUNTag   = "tun-in"
	xrayDNSInTag = "omnilink-dns"
	xrayDNSOut   = "omnilink-tun-dns"
)

var xrayOutboundTag = regexp.MustCompile(`^ol-[0-9a-f]{16}$`)
var xrayGeoName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)
var xrayHost = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

func xrayObject(v any) map[string]any { obj, _ := v.(map[string]any); return obj }
func xrayString(v any) string         { s, _ := v.(string); return s }
func xrayItems(v any) []any           { items, _ := v.([]any); return items }

func xrayExactFields(o map[string]any, list string) bool {
	fields := strings.Fields(list)
	for key := range o {
		if !slices.Contains(fields, key) {
			return false
		}
	}
	return true
}

func xrayStrings(v any) ([]string, bool) {
	items, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok || s == "" {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func xrayEqualsStrings(v any, expected ...string) bool {
	got, ok := xrayStrings(v)
	return ok && slices.Equal(got, expected)
}

func xrayPort(v any, low int) bool {
	p, ok := v.(float64)
	return ok && p >= float64(low) && p <= 65535 && p == float64(uint16(p))
}

func xrayAddress(v any) bool {
	s := xrayString(v)
	if ip, err := netip.ParseAddr(s); err == nil {
		return ip.Zone() == ""
	}
	return len(s) <= 253 && xrayHost.MatchString(s)
}

func xrayIP(v any) bool {
	ip, err := netip.ParseAddr(xrayString(v))
	return err == nil && ip.Zone() == ""
}

func xrayDNSIP(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsGlobalUnicast() && ip.Zone() == ""
}

func xrayURL(v any, dns bool) bool {
	if dns && xrayDNSIP(xrayString(v)) {
		return true
	}
	u, err := url.Parse(xrayString(v))
	if err != nil || u.User != nil || u.Fragment != "" || u.Opaque != "" || !xrayAddress(u.Hostname()) {
		return false
	}
	if !dns {
		return u.Scheme == "https" || u.Scheme == "http"
	}
	return xrayDNSIP(u.Hostname()) && (u.Scheme == "https" || u.Scheme == "tcp" || u.Scheme == "udp")
}

func validateXrayTopology(cfg map[string]any) bool {
	log := xrayObject(cfg["log"])
	switch log["loglevel"] {
	case "none", "debug", "info", "warning", "error":
	default:
		return false
	}
	inTags := map[string]bool{xrayDNSInTag: true}
	for _, raw := range xrayItems(cfg["inbounds"]) {
		o := xrayObject(raw)
		tag := xrayString(o["tag"])
		if tag == "" || inTags[tag] || strings.HasPrefix(tag, "omnilink-") {
			return false
		}
		inTags[tag] = true
		s := xrayObject(o["settings"])
		switch o["protocol"] {
		case "tun":
			sniff := xrayObject(o["sniffing"])
			mtu, mtuOK := s["mtu"].(float64)
			if tag != xrayTUNTag || len(o) != 4 || sniff["enabled"] != true || sniff["routeOnly"] != true ||
				!xrayEqualsStrings(sniff["destOverride"], "http", "tls", "quic") || len(s) != 5 || s["name"] != "omnilink-xray" || !mtuOK || mtu < 1280 || mtu > 9000 || mtu != float64(int(mtu)) || s["autoOutboundsInterface"] != "auto" ||
				!xrayEqualsStrings(s["gateway"], "172.31.255.1/30", "fdfe:dcba:9876::1/126") ||
				!xrayEqualsStrings(s["autoSystemRoutingTable"], "0.0.0.0/1", "128.0.0.0/1", "::/1", "8000::/1") {
				return false
			}
		case "socks", "http":
			ip, err := netip.ParseAddr(xrayString(o["listen"]))
			if tag == xrayTUNTag || o["sniffing"] != nil || err != nil || !ip.IsLoopback() || ip.Zone() != "" || !xrayPort(o["port"], 1024) || s == nil {
				return false
			}
			if o["protocol"] == "socks" {
				if !xrayExactFields(s, "udp accounts auth") || s["udp"] != false ||
					(s["auth"] != nil && s["auth"] != "password") || (len(xrayItems(s["accounts"])) > 0) != (s["auth"] == "password") {
					return false
				}
			} else if !xrayExactFields(s, "accounts") {
				return false
			}
		default:
			return false
		}
	}
	if !inTags[xrayTUNTag] {
		return false
	}

	outTags := make(map[string]string)
	out := xrayItems(cfg["outbounds"])
	if len(out) < 3 || xrayObject(out[0])["protocol"] != "blackhole" {
		return false
	}
	for _, raw := range out {
		o := xrayObject(raw)
		tag, proto := xrayString(o["tag"]), xrayString(o["protocol"])
		if outTags[tag] != "" || (tag != xrayDNSOut && !xrayOutboundTag.MatchString(tag)) {
			return false
		}
		outTags[tag] = proto
		if !checkXrayOutbound(o, inTags, tag, proto) {
			return false
		}
	}
	if outTags[xrayDNSOut] != "dns" {
		return false
	}
	for _, raw := range out {
		o := xrayObject(raw)
		if p := xrayObject(o["proxySettings"]); p != nil {
			tag := xrayString(p["tag"])
			if !xrayOutboundTag.MatchString(tag) || outTags[tag] == "" || tag == xrayString(o["tag"]) || p["transportLayer"] != true {
				return false
			}
		}
	}
	return checkXrayRouting(cfg, inTags, outTags)
}

func checkXrayOutbound(o map[string]any, inTags map[string]bool, tag, proto string) bool {
	s := xrayObject(o["settings"])
	if tag == xrayDNSOut {
		return proto == "dns" && len(o) == 2
	}
	switch proto {
	case "blackhole", "freedom":
		return len(o) == 2
	case "loopback":
		in := "omnilink-loop-" + tag
		if len(o) != 3 || inTags[in] || !xrayExactFields(s, "inboundTag") || s["inboundTag"] != in {
			return false
		}
		inTags[in] = true
		return true
	case "vless", "vmess":
		if !xrayExactFields(s, "address port id encryption flow security") || !xrayIP(s["address"]) || !xrayPort(s["port"], 1) || xrayString(s["id"]) == "" {
			return false
		}
	case "socks", "http", "trojan", "shadowsocks":
		servers := xrayItems(s["servers"])
		if !xrayExactFields(s, "servers") || len(servers) != 1 {
			return false
		}
		server := xrayObject(servers[0])
		if !xrayIP(server["address"]) || !xrayPort(server["port"], 1) {
			return false
		}
	default:
		return false
	}
	stream := xrayObject(o["streamSettings"])
	if stream != nil {
		for key, v := range stream {
			switch key {
			case "security":
				if v != "tls" && v != "reality" {
					return false
				}
			case "network":
				if !slices.Contains([]string{"raw", "ws", "grpc", "httpupgrade", "xhttp"}, xrayString(v)) || (v == "xhttp" && proto != "vless") {
					return false
				}
			case "tlsSettings", "realitySettings":
			default:
				headers := xrayObject(xrayObject(v)["headers"])
				seen := make(map[string]bool, len(headers))
				for name, raw := range headers {
					value, ok := raw.(string)
					key := strings.ToLower(name)
					if !ok || !httpguts.ValidHeaderFieldName(name) || !httpguts.ValidHeaderFieldValue(value) || seen[key] || key == "host" {
						return false
					}
					seen[key] = true
				}
			}
		}
	}
	return true
}

func checkXrayRouting(cfg map[string]any, inTags map[string]bool, outTags map[string]string) bool {
	dns := xrayObject(cfg["dns"])
	if dns["tag"] != xrayDNSInTag {
		return false
	}
	servers, ok := xrayStrings(dns["servers"])
	if !ok || len(servers) == 0 || slices.ContainsFunc(servers, func(s string) bool { return !xrayURL(s, true) }) {
		return false
	}
	routing := xrayObject(cfg["routing"])
	if routing["domainStrategy"] != "AsIs" && routing["domainStrategy"] != "IPOnDemand" {
		return false
	}
	balancers := make(map[string][]string)
	for _, raw := range xrayItems(routing["balancers"]) {
		b := xrayObject(raw)
		tag, fallback := xrayString(b["tag"]), xrayString(b["fallbackTag"])
		if tag == "" || balancers[tag] != nil || strings.HasPrefix(tag, "omnilink-") || fallback == xrayDNSOut || outTags[fallback] == "" {
			return false
		}
		switch xrayObject(b["strategy"])["type"] {
		case "leastPing", "roundRobin", "random":
		default:
			return false
		}
		selectors, ok := xrayStrings(b["selector"])
		if !ok || len(selectors) == 0 || slices.ContainsFunc(selectors, func(s string) bool {
			return s != "omnilink-select-no-outbounds" && (!xrayOutboundTag.MatchString(s) || outTags[s] == "")
		}) {
			return false
		}
		balancers[tag] = []string{fallback}
		for _, s := range selectors {
			if outTags[s] != "" {
				balancers[tag] = append(balancers[tag], s)
			}
		}
	}
	rules := xrayItems(routing["rules"])
	if len(rules) == 0 {
		return false
	}
	first := xrayObject(rules[0])
	if len(first) != 4 || first["port"] != float64(53) || first["outboundTag"] != xrayDNSOut || !xrayEqualsStrings(first["inboundTag"], xrayTUNTag) {
		return false
	}
	for i, raw := range rules {
		rule := xrayObject(raw)
		outTag, balancer := xrayString(rule["outboundTag"]), xrayString(rule["balancerTag"])
		in, ok := xrayStrings(rule["inboundTag"])
		if rule["type"] != "field" || !ok || len(in) == 0 || slices.ContainsFunc(in, func(tag string) bool { return !inTags[tag] }) ||
			(i > 0 && outTag == xrayDNSOut) || (outTag == "") == (balancer == "") || (outTag != "" && outTags[outTag] == "") || (balancer != "" && balancers[balancer] == nil) {
			return false
		}
		if values, exists := rule["domain"]; exists {
			domains, ok := xrayStrings(values)
			if !ok || slices.ContainsFunc(domains, func(s string) bool {
				prefix, value, found := strings.Cut(s, ":")
				if prefix == "geosite" {
					return !xrayGeoName.MatchString(value)
				}
				return !found || value == "" || !slices.Contains([]string{"full", "domain", "regexp"}, prefix)
			}) {
				return false
			}
		}
		if values, exists := rule["ip"]; exists {
			addresses, ok := xrayStrings(values)
			if !ok || slices.ContainsFunc(addresses, func(s string) bool {
				if name, geo := strings.CutPrefix(s, "geoip:"); geo {
					return !xrayGeoName.MatchString(name)
				}
				_, prefix := netip.ParsePrefix(s)
				_, addr := netip.ParseAddr(s)
				return prefix != nil && addr != nil
			}) {
				return false
			}
		}
	}
	if observation := xrayObject(cfg["observatory"]); observation != nil {
		selectors, ok := xrayStrings(observation["subjectSelector"])
		if !ok || len(selectors) == 0 || !xrayURL(observation["probeURL"], false) || observation["enableConcurrency"] != false ||
			slices.ContainsFunc(selectors, func(s string) bool {
				return s != "omnilink-observatory-no-outbounds" && (!xrayOutboundTag.MatchString(s) || outTags[s] == "")
			}) {
			return false
		}
	}
	metadata := xrayObject(cfg["omnilink"])
	tags := xrayObject(metadata["tags"])
	if outTags[xrayString(tags["REJECT"])] != "blackhole" || outTags[xrayString(tags["DIRECT"])] != "freedom" {
		return false
	}
	for _, raw := range tags {
		tag := xrayString(raw)
		if !xrayOutboundTag.MatchString(tag) || outTags[tag] == "" {
			return false
		}
	}
	for _, raw := range xrayItems(metadata["groups"]) {
		g := xrayObject(raw)
		name := xrayString(g["name"])
		if balancers[name] == nil || outTags[xrayString(tags[name])] != "loopback" {
			return false
		}
		members, ok := xrayStrings(g["members"])
		if !ok || len(members) == 0 {
			return false
		}
		for _, m := range members {
			t := xrayString(tags[m])
			if t == "" {
				return false
			}
			balancers[name] = append(balancers[name], t)
		}
	}
	return xrayAcyclic(cfg, rules, balancers)
}

// Xray's loopback outbounds can redispatch into user routing rules. Reject
// recursion through chains, balancer fallbacks, and live group selections
// before the privileged engine starts handling traffic.
func xrayAcyclic(cfg map[string]any, rules []any, balancers map[string][]string) bool {
	edges := make(map[string][]string)
	// Separate balancer vertices avoid expanding every selector once per
	// inbound/rule reference. Native outbound tags cannot start with '#'.
	for tag, destinations := range balancers {
		edges["#"+tag] = destinations
	}
	loopbacks := make(map[string]string)
	for _, raw := range xrayItems(cfg["outbounds"]) {
		o := xrayObject(raw)
		tag := xrayString(o["tag"])
		if p := xrayObject(o["proxySettings"]); p != nil {
			edges[tag] = append(edges[tag], xrayString(p["tag"]))
		}
		if o["protocol"] == "loopback" {
			loopbacks["omnilink-loop-"+tag] = tag
		}
	}
	for _, raw := range rules {
		rule := xrayObject(raw)
		in, _ := xrayStrings(rule["inboundTag"])
		for _, tag := range in {
			if source := loopbacks[tag]; source != "" {
				if target := xrayString(rule["outboundTag"]); target != "" {
					edges[source] = append(edges[source], target)
				} else {
					edges[source] = append(edges[source], "#"+xrayString(rule["balancerTag"]))
				}
			}
		}
	}
	degree := make(map[string]int)
	for source, targets := range edges {
		degree[source] += 0
		for _, target := range targets {
			degree[target]++
		}
	}
	queue := make([]string, 0, len(degree))
	for tag, n := range degree {
		if n == 0 {
			queue = append(queue, tag)
		}
	}
	for i := 0; i < len(queue); i++ {
		for _, tag := range edges[queue[i]] {
			degree[tag]--
			if degree[tag] == 0 {
				queue = append(queue, tag)
			}
		}
	}
	return len(queue) == len(degree)
}
