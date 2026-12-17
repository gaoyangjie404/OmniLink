package xray

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"

	"github.com/chenhg5/linker/internal/core"
)

const (
	systemTUNName = "omnilink-xray"
	probeTag      = "omnilink-private-probe"
	apiTag        = "omnilink-private-api"
	apiUser       = "omnilink-api"
)

type metadata struct {
	Groups []core.GroupState `json:"groups"`
	Tags   map[string]string `json:"tags"`
}

type object map[string]json.RawMessage

func (o object) set(k string, v any) {
	o[k], _ = json.Marshal(v)
}

type listenSpec struct {
	Tag      string `json:"tag"`
	Protocol string `json:"protocol"`
	Listen   string `json:"listen"`
	Port     uint16 `json:"port"`
	Settings struct {
		UDP bool `json:"udp"`
	} `json:"settings"`
}

func (s listenSpec) address() string {
	host := s.Listen
	if host == "" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, strconv.Itoa(int(s.Port)))
}

type document struct {
	raw       object
	meta      metadata
	inbounds  []object
	listeners []listenSpec
	tcpIdx    []int
	tun       bool
	routing   object
	rules     []json.RawMessage
}

func readConfig(b []byte) (document, error) { return readConfigMode(b, false) }

func readConfigMode(b []byte, systemTUN bool) (document, error) {
	var d document
	if err := json.Unmarshal(b, &d.raw); err != nil || d.raw == nil {
		return d, errors.New("invalid Xray configuration JSON")
	}
	if err := json.Unmarshal(d.raw["omnilink"], &d.meta); err != nil || len(d.meta.Tags) == 0 {
		return d, errors.New("invalid Xray runtime metadata")
	}
	delete(d.raw, "omnilink")
	// Runtime-only management is always generated below; native overrides
	// must not introduce a second administrative listener.
	delete(d.raw, "api")
	delete(d.raw, "metrics")
	delete(d.raw, "reverse")
	if err := json.Unmarshal(d.raw["inbounds"], &d.inbounds); err != nil {
		return d, errors.New("invalid Xray proxy listeners")
	}
	var listeners []listenSpec
	if err := json.Unmarshal(d.raw["inbounds"], &listeners); err != nil || len(listeners) == 0 {
		return d, errors.New("Xray needs at least one TCP proxy listener")
	}
	inboundTags := make(map[string]bool, len(listeners))
	for i, l := range listeners {
		if l.Tag == "" || l.Tag == probeTag || inboundTags[l.Tag] {
			return d, errors.New("Xray needs uniquely tagged inbound listeners")
		}
		inboundTags[l.Tag] = true
		if l.Protocol == "tun" {
			if !systemTUN || l.Tag != "tun-in" || !validSystemTUNInbound(d.inbounds[i]) {
				return d, errors.New("Xray TUN is only supported through the system Helper with its fixed interface settings")
			}
			d.tun = true
			continue
		}
		if l.Port == 0 ||
			(l.Protocol != "socks" && l.Protocol != "http") || l.Settings.UDP {
			return d, errors.New("Xray supports only uniquely tagged HTTP or SOCKS listeners without UDP")
		}
		if systemTUN && (l.Port < 1024 || (l.Listen != "127.0.0.1" && l.Listen != "::1")) {
			return d, errors.New("Xray TUN TCP proxies must use a non-privileged loopback port")
		}
		d.listeners = append(d.listeners, l)
		d.tcpIdx = append(d.tcpIdx, i)
	}
	if systemTUN && !d.tun {
		return d, errors.New("the Xray system Helper requires a TUN inbound")
	}
	var outbounds []struct {
		Tag      string `json:"tag"`
		Protocol string `json:"protocol"`
	}
	if err := json.Unmarshal(d.raw["outbounds"], &outbounds); err != nil {
		return d, errors.New("invalid Xray proxy outbounds")
	}
	outboundTags := make(map[string]string, len(outbounds))
	for _, o := range outbounds {
		if o.Tag == "" || o.Tag == apiTag || outboundTags[o.Tag] != "" || o.Protocol == "" {
			return d, errors.New("invalid or reserved Xray outbound tag")
		}
		outboundTags[o.Tag] = o.Protocol
	}
	if outboundTags[d.meta.Tags["REJECT"]] != "blackhole" {
		return d, errors.New("Xray configuration needs a reject outbound")
	}
	for _, tag := range d.meta.Tags {
		if outboundTags[tag] == "" {
			return d, errors.New("Xray metadata references a missing outbound")
		}
	}
	groups := make(map[string]bool, len(d.meta.Groups))
	for _, g := range d.meta.Groups {
		if g.Name == "" || groups[g.Name] || len(g.Members) == 0 {
			return d, errors.New("invalid Xray policy group metadata")
		}
		groups[g.Name] = true
		for _, member := range g.Members {
			if d.meta.Tags[member] == "" {
				return d, errors.New("Xray policy group references an unknown member")
			}
		}
		if g.Type == "select" && !slices.Contains(g.Members, g.Selected) {
			return d, errors.New("Xray select group has an invalid default member")
		}
	}
	if err := json.Unmarshal(d.raw["routing"], &d.routing); err != nil || d.routing == nil {
		return d, errors.New("invalid Xray routing configuration")
	}
	if r := d.routing["rules"]; len(r) != 0 {
		if err := json.Unmarshal(r, &d.rules); err != nil {
			return d, errors.New("invalid Xray routing rules")
		}
	}
	return d, nil
}

// Defensive TUN-only check; Helper configuration policy independently
// validates every field of the full elevated configuration before forwarding.
func validSystemTUNInbound(inbound object) bool {
	if len(inbound) != 4 {
		return false
	}
	var sniffRaw, raw object
	var sniff struct {
		Enabled   bool     `json:"enabled"`
		RouteOnly bool     `json:"routeOnly"`
		Overrides []string `json:"destOverride"`
	}
	if json.Unmarshal(inbound["sniffing"], &sniffRaw) != nil || len(sniffRaw) != 3 ||
		json.Unmarshal(inbound["sniffing"], &sniff) != nil || !sniff.Enabled || !sniff.RouteOnly ||
		!slices.Equal(sniff.Overrides, []string{"http", "tls", "quic"}) {
		return false
	}
	for _, key := range []string{"enabled", "routeOnly", "destOverride"} {
		if sniffRaw[key] == nil {
			return false
		}
	}
	var settings struct {
		Name      string   `json:"name"`
		MTU       int      `json:"mtu"`
		Gateway   []string `json:"gateway"`
		Routes    []string `json:"autoSystemRoutingTable"`
		Interface string   `json:"autoOutboundsInterface"`
	}
	if json.Unmarshal(inbound["settings"], &raw) != nil || len(raw) != 5 || json.Unmarshal(inbound["settings"], &settings) != nil {
		return false
	}
	for _, key := range []string{"name", "mtu", "gateway", "autoSystemRoutingTable", "autoOutboundsInterface"} {
		if raw[key] == nil {
			return false
		}
	}
	return settings.Name == systemTUNName && settings.MTU >= 1280 && settings.MTU <= 9000 &&
		settings.Interface == "auto" &&
		slices.Equal(settings.Gateway, []string{"172.31.255.1/30", "fdfe:dcba:9876::1/126"}) &&
		slices.Equal(settings.Routes, []string{"0.0.0.0/1", "128.0.0.0/1", "::/1", "8000::/1"})
}

type probeAuth struct {
	users    map[string]string // logical outbound -> private SOCKS username
	password string
}

func (d document) engineConfig(backends []int, probePort int) ([]byte, probeAuth, error) {
	var auth probeAuth
	if len(backends) != 0 && len(backends) != len(d.listeners) {
		return nil, auth, errors.New("Xray listener plan does not match its inbound configuration")
	}
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, auth, errors.New("could not generate Xray control credentials")
	}
	auth.password = hex.EncodeToString(b[:])
	auth.users = make(map[string]string, len(d.meta.Tags))
	accounts := []map[string]string{{"user": apiUser, "pass": auth.password}}
	privateRules := []json.RawMessage{}
	appendRule := func(user, outbound string) {
		rule := map[string]any{"type": "field", "inboundTag": []string{probeTag}, "outboundTag": outbound}
		if user != "" {
			rule["user"] = []string{user}
		}
		raw, _ := json.Marshal(rule)
		privateRules = append(privateRules, raw)
	}
	appendRule(apiUser, apiTag)
	names := make([]string, 0, len(d.meta.Tags))
	for name := range d.meta.Tags {
		names = append(names, name)
	}
	slices.Sort(names)
	for i, name := range names {
		user := fmt.Sprintf("omnilink-probe-%d", i)
		auth.users[name] = user
		accounts = append(accounts, map[string]string{"user": user, "pass": auth.password})
		appendRule(user, d.meta.Tags[name])
	}
	appendRule("", d.meta.Tags["REJECT"])
	var probe object = make(object)
	probe.set("tag", probeTag)
	probe.set("listen", "127.0.0.1")
	probe.set("port", probePort)
	probe.set("protocol", "socks")
	probe.set("settings", map[string]any{"auth": "password", "accounts": accounts, "udp": false})
	inbounds := append(slices.Clone(d.inbounds), probe)
	for i, p := range backends {
		inbounds[d.tcpIdx[i]].set("listen", "127.0.0.1")
		inbounds[d.tcpIdx[i]].set("port", p)
	}
	d.raw.set("inbounds", inbounds)
	if len(d.raw["observatory"]) == 0 && len(d.raw["burstObservatory"]) == 0 {
		// Xray's random/round-robin balancers still require the
		// observatory feature. No outbound uses this reserved prefix.
		d.raw.set("observatory", map[string]any{"subjectSelector": []string{"omnilink-no-observation"}})
	}
	services := []string{"RoutingService", "ObservatoryService"}
	d.raw.set("api", map[string]any{"tag": apiTag, "services": services})
	d.routing.set("rules", append(privateRules, d.rules...))
	d.raw.set("routing", d.routing)
	out, err := json.Marshal(d.raw)
	if err != nil {
		return nil, auth, errors.New("could not encode Xray configuration")
	}
	return out, auth, nil
}
