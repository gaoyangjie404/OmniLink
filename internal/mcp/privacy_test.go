package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// With privacy mode on, tool results are masked like the app UI: node
// and subscription names, domains, IPs and links, while latency,
// traffic and switches stay readable. With it off, results pass
// through untouched.
func TestPrivacyRedaction(t *testing.T) {
	privacy := true
	call := func(_ context.Context, method, path string, in, out any) error {
		var body json.RawMessage
		raw := &body
		defer func() {
			if r, ok := out.(*json.RawMessage); ok {
				*r = body
			} else {
				_ = json.Unmarshal(body, out)
			}
		}()
		switch path {
		case "/v1/status?brief=true", "/v1/status":
			if privacy {
				*raw = json.RawMessage(`{"privacy_mode":true,"groups":[{"name":"Proxy","selected":"Tokyo 01","members":["Tokyo 01","DIRECT"]}]}`)
			} else {
				*raw = json.RawMessage(`{"groups":[{"name":"Proxy","selected":"Tokyo 01","members":["Tokyo 01","DIRECT"]}]}`)
			}
		case "/v1/nodes":
			*raw = json.RawMessage(`{"nodes":[{"name":"Tokyo 01","server":"jp1.example.net","type":"shadowsocks"}]}`)
		case "/v1/subscriptions":
			*raw = json.RawMessage(`{"subscriptions":[{"name":"MySub","url":"https://sub.example.com/link?token=SECRET"}]}`)
		case "/v1/requests":
			*raw = json.RawMessage(`{"requests":[{"host":"chatgpt.com","dest_ip":"203.0.113.24","chain":["Proxy","Tokyo 01"],"upload":1234}],"total":1}`)
		default:
			*raw = json.RawMessage(`{"ok":true}`)
		}
		return nil
	}
	line := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_requests","arguments":{}}}`
	text := func() string {
		res := run(t, call, line)
		return res[0]["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	}
	got := text()
	for _, leak := range []string{"Tokyo", "chatgpt", "203.0.113.24"} {
		if strings.Contains(got, leak) {
			t.Fatalf("privacy on leaks %q: %s", leak, got)
		}
	}
	for _, keep := range []string{"••••••.com", "•••.•••.•••.•••", "•••••• 01", "1234", `"total":1`} {
		if !strings.Contains(got, keep) {
			t.Fatalf("privacy on lost %q: %s", keep, got)
		}
	}
	// The result is still valid JSON with the same structure.
	var v map[string]any
	if err := json.Unmarshal([]byte(got), &v); err != nil || v["total"].(float64) != 1 {
		t.Fatalf("structure broken: %v %s", err, got)
	}
	privacy = false
	if got := text(); !strings.Contains(got, "Tokyo 01") || !strings.Contains(got, "chatgpt.com") {
		t.Fatalf("privacy off changed the result: %s", got)
	}
}

func TestRedactTextAndURL(t *testing.T) {
	names := []string{"Tokyo 01", "MySub"}
	got := redactText("node Tokyo 01 via https://sub.example.com/link?token=SECRET from 203.0.113.24 (MySub)", names)
	for _, leak := range []string{"Tokyo", "SECRET", "sub.example", "203.0.113", "MySub"} {
		if strings.Contains(got, leak) {
			t.Fatalf("leaks %q: %s", leak, got)
		}
	}
	if !strings.Contains(got, "•••••• 01") {
		t.Fatalf("trailing number lost: %s", got)
	}
}
