package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// use_subscription by name switches the active subscription; the older
// source form still goes to lines/from.
func TestUseSubscriptionTool(t *testing.T) {
	var got []string
	call := func(ctx context.Context, method, path string, in, out any) error {
		if path != "/v1/status?brief=true" {
			b, _ := json.Marshal(in)
			got = append(got, method+" "+path+" "+string(b))
		}
		*(out.(*json.RawMessage)) = []byte(`{"ok":true}`)
		return nil
	}
	res := run(t, call,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_subscription","arguments":{"name":"airport"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"use_subscription","arguments":{"source":"all","dry_run":true}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"use_subscription","arguments":{}}}`,
	)
	if len(res) != 3 {
		t.Fatalf("replies: %v", res)
	}
	want := []string{
		`POST /v1/subscriptions/active {"dry_run":false,"name":"airport"}`,
		`POST /v1/lines/from {"dry_run":true,"source":"all"}`,
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("calls = %v", got)
	}
	r3 := res[2]["result"].(map[string]any)
	if r3["isError"] != true {
		t.Fatalf("empty arguments accepted: %v", r3)
	}
}
