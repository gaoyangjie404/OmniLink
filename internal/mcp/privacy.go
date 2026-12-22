package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strings"
)

// Privacy mode (the app's screenshot masking) redacts MCP results the
// same way: exit IPs, domains, node and subscription names and links
// are masked before a tool result reaches the agent. The daemon's
// status says whether it is on; the names to mask are read from the
// daemon (status groups, nodes, subscriptions), so a name is masked
// wherever it appears, not only in name fields.

func privacyOn(ctx context.Context, c Caller) bool {
	var raw json.RawMessage
	if err := c(ctx, http.MethodGet, "/v1/status?brief=true", map[string]any{}, &raw); err != nil {
		return false
	}
	var st struct {
		PrivacyMode bool `json:"privacy_mode"`
	}
	return json.Unmarshal(raw, &st) == nil && st.PrivacyMode
}

// privacyNames collects the node, group, nickname and subscription
// names the daemon knows, longest first (so a name containing another
// is masked whole).
func privacyNames(ctx context.Context, c Caller) []string {
	seen := map[string]bool{}
	var names []string
	var add func(v any)
	add = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				if s, ok := x.(string); ok {
					switch k {
					case "name", "nickname", "selected", "now", "node", "member", "file_name", "active_subscription":
						if len([]rune(s)) >= 2 && s != "DIRECT" && s != "REJECT" && !seen[s] {
							seen[s] = true
							names = append(names, s)
						}
					}
				}
				add(x)
			}
		case []any:
			for _, x := range v {
				add(x)
			}
		}
	}
	for _, path := range []string{"/v1/status", "/v1/nodes", "/v1/subscriptions"} {
		var out json.RawMessage
		if err := c(ctx, http.MethodGet, path, map[string]any{}, &out); err != nil {
			continue
		}
		var v any
		if json.Unmarshal(out, &v) == nil {
			add(v)
		}
		if len(names) > 4000 {
			break
		}
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	return names
}

var (
	ipv4Re   = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	urlRe    = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s"'<>]+`)
	domainRe = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+(?:com|net|org|io|cn|co|me|tv|cc|xyz|top|site|online|app|dev|ai|so|gg|sh|jp|hk|tw|us|uk|de|fr|nl|sg|kr|info|biz|pro|cloud|link|live|fun|vip|club|work|world|today|page|run|one|icu|monster|rest|quest|bond|cfd|sbs|lat|digital|network|systems|technology|services|solutions|company|group|global|host|zone|website|space|store|tech|mobi|name|museum|travel|jobs|tel|asia|gov|edu|mil|int|arpa|onion|local|lan|internal|home)\b`)
)

// maskName keeps a trailing number ("Tokyo 01" -> "•••••• 01"), like
// the app's privacy mode.
func maskName(s string) string {
	fields := strings.Fields(s)
	if len(fields) > 1 {
		last := fields[len(fields)-1]
		numeric := true
		for _, r := range last {
			if r < '0' || r > '9' {
				numeric = false
			}
		}
		if numeric {
			return "•••••• " + last
		}
	}
	return "••••••"
}

// maskHost keeps the suffix ("chatgpt.com" -> "••••••.com"); an IP
// becomes fixed-length dots so its length does not leak.
func maskHost(s string) string {
	if ipv4Re.MatchString(s) && strings.Trim(ipv4Re.ReplaceAllString(s, ""), "0123456789.:") == "" {
		return "•••.•••.•••.•••"
	}
	if strings.Contains(s, ":") && !strings.Contains(s, ".") {
		return "••••:••••:••••::••••"
	}
	if i := strings.LastIndex(s, "."); i > 0 && i < len(s)-1 {
		return "••••••" + s[i:]
	}
	return "••••••"
}

func maskURL(s string) string {
	i := strings.Index(s, "://")
	if i < 0 {
		return maskHost(s)
	}
	rest := s[i+3:]
	host, tail := rest, ""
	if j := strings.IndexAny(rest, "/?#"); j >= 0 {
		host, tail = rest[:j], rest[j:]
	}
	if at := strings.LastIndex(host, "@"); at >= 0 {
		host = host[at+1:]
	}
	out := s[:i+3] + maskHost(host)
	if tail != "" {
		// Keep the path shape, mask query values (tokens live there).
		if q := strings.Index(tail, "?"); q >= 0 {
			out += tail[:q+1] + "•••"
		} else {
			out += "/…"
		}
	}
	return out
}

// redactText masks IPs, URLs, domains and known names in free text
// (log lines, error messages, profile YAML).
func redactText(s string, names []string) string {
	s = urlRe.ReplaceAllStringFunc(s, maskURL)
	s = ipv4Re.ReplaceAllString(s, "•••.•••.•••.•••")
	s = domainRe.ReplaceAllStringFunc(s, maskHost)
	for _, n := range names {
		if strings.Contains(s, n) {
			s = strings.ReplaceAll(s, n, maskName(n))
		}
	}
	return s
}

var secretKeys = []string{"password", "uuid", "token", "secret", "private", "psk", "auth_key", "api_key"}
var hostKeys = map[string]bool{
	"server": true, "host": true, "hostname": true, "dest_ip": true,
	"source_ip": true, "ip": true, "address": true, "gateway": true,
	"listen": true, "last_host": true,
}

// redactValue walks a decoded JSON value: secret and host fields by
// key, everything else by pattern and known names. The structure (and
// every non-sensitive value: latency, traffic, switches) is kept.
func redactValue(v any, key string, names []string) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = redactValue(x, strings.ToLower(k), names)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = redactValue(x, key, names)
		}
		return out
	case string:
		for _, sk := range secretKeys {
			if strings.Contains(key, sk) {
				return "•••"
			}
		}
		switch {
		case key == "url" || strings.HasSuffix(key, "_url") || key == "link":
			return maskURL(v)
		case hostKeys[key]:
			// listen is host:port; the port is not sensitive.
			if i := strings.LastIndex(v, ":"); key == "listen" && i > 0 {
				return maskHost(v[:i]) + v[i:]
			}
			return maskHost(v)
		default:
			return redactText(v, names)
		}
	default:
		return v
	}
}

// redactResult masks one tool result when privacy mode is on.
func redactResult(ctx context.Context, c Caller, out any) any {
	if !privacyOn(ctx, c) {
		return out
	}
	names := privacyNames(ctx, c)
	if raw, ok := out.(json.RawMessage); ok {
		var v any
		if json.Unmarshal(raw, &v) != nil {
			return redactText(string(raw), names)
		}
		return redactValue(v, "", names)
	}
	return redactValue(out, "", names)
}
