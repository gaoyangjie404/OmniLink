package daemon

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/profile"
)

// A profile with no subscriptions must still serialize list fields as
// empty arrays, not null: the Settings page maps over them and crashed
// (v0.5.0) when subscriptions came back null.
func TestGetOverrideConfigEmptyLists(t *testing.T) {
	s := &Service{prof: &profile.Profile{}}
	out := s.GetOverrideConfig()
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"subscriptions":[]`, `"custom_rules":[]`, `"rule_sets":[]`} {
		if !strings.Contains(string(b), field) {
			t.Errorf("missing %s in %s", field, b)
		}
	}
}
