// Package overridecfg applies Clash Verge Rev style (design reference:
// clash-verge-rev/clash-verge-rev enhance chain, GPL-3.0; global
// merge+script first, then subscription merge+script) Merge (YAML fragment)
// and Script (JS main(config)) overrides to a generated core config,
// for both sing-box JSON and mihomo YAML.
package overridecfg

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"
	"gopkg.in/yaml.v3"
)

// Entry is one override in application order.
type Entry struct {
	Name   string // for warnings, e.g. "global merge"
	Merge  string
	Script string
}

// Apply runs entries over config (JSON when jsonOut, else YAML).
// A failing entry is skipped and reported in warnings; the config
// from the entries that succeeded is returned.
func Apply(config []byte, jsonOut bool, entries []Entry) ([]byte, []string) {
	var warnings []string
	var root map[string]any
	if err := yaml.Unmarshal(config, &root); err != nil || root == nil {
		return config, []string{"override: generated config unreadable, overrides skipped"}
	}
	changed := false
	for _, e := range entries {
		if strings.TrimSpace(e.Merge) != "" {
			var frag map[string]any
			if err := yaml.Unmarshal([]byte(e.Merge), &frag); err != nil {
				warnings = append(warnings, fmt.Sprintf("override %s: %v", e.Name, err))
			} else if frag != nil {
				applyMerge(root, frag, jsonOut)
				changed = true
			}
		}
		if strings.TrimSpace(e.Script) != "" {
			out, err := runScript(e.Script, root)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("override %s: %v", e.Name, err))
			} else {
				root = out
				changed = true
			}
		}
	}
	if !changed {
		return config, warnings
	}
	var b []byte
	var err error
	if jsonOut {
		b, err = json.Marshal(root)
	} else {
		b, err = yaml.Marshal(root)
	}
	if err != nil {
		return config, append(warnings, "override: "+err.Error())
	}
	return b, warnings
}

// ValidateMerge checks YAML syntax; ValidateScript checks JS syntax.
func ValidateMerge(text string) error {
	var frag map[string]any
	if err := yaml.Unmarshal([]byte(text), &frag); err != nil {
		return err
	}
	if strings.TrimSpace(text) != "" && frag == nil {
		return fmt.Errorf("merge override must be a YAML mapping")
	}
	return nil
}

func ValidateScript(text string) error {
	_, err := goja.Compile("script", text, false)
	return err
}

func applyMerge(root, frag map[string]any, jsonOut bool) {
	for k, v := range frag {
		switch k {
		case "prepend-rules":
			prependList(root, rulesPath(jsonOut), v)
		case "append-rules":
			appendList(root, rulesPath(jsonOut), v)
		case "prepend-proxies":
			prependList(root, proxiesPath(jsonOut), v)
		case "append-proxies":
			appendList(root, proxiesPath(jsonOut), v)
		case "prepend-proxy-groups":
			prependList(root, groupsPath(jsonOut), v)
		case "append-proxy-groups":
			appendList(root, groupsPath(jsonOut), v)
		default:
			root[k] = deepMerge(root[k], v)
		}
	}
}

func rulesPath(jsonOut bool) []string {
	if jsonOut {
		return []string{"route", "rules"}
	}
	return []string{"rules"}
}
func proxiesPath(jsonOut bool) []string {
	if jsonOut {
		return []string{"outbounds"}
	}
	return []string{"proxies"}
}
func groupsPath(jsonOut bool) []string {
	if jsonOut {
		return []string{"outbounds"}
	}
	return []string{"proxy-groups"}
}

func getList(root map[string]any, path []string) []any {
	cur := any(root)
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	l, _ := cur.([]any)
	return l
}

func setList(root map[string]any, path []string, list []any) {
	cur := root
	for _, p := range path[:len(path)-1] {
		next, ok := cur[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[p] = next
		}
		cur = next
	}
	cur[path[len(path)-1]] = list
}

func asList(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	return []any{v}
}

func prependList(root map[string]any, path []string, v any) {
	setList(root, path, append(asList(v), getList(root, path)...))
}
func appendList(root map[string]any, path []string, v any) {
	setList(root, path, append(getList(root, path), asList(v)...))
}

// deepMerge merges maps recursively; other values replace.
func deepMerge(dst, src any) any {
	dm, dok := dst.(map[string]any)
	sm, sok := src.(map[string]any)
	if !dok || !sok {
		return src
	}
	for k, v := range sm {
		dm[k] = deepMerge(dm[k], v)
	}
	return dm
}

func runScript(script string, root map[string]any) (map[string]any, error) {
	vm := goja.New()
	// console.* like Clash Verge Rev scripts expect; logs are dropped.
	_, _ = vm.RunString("var console={log:function(){},info:function(){},warn:function(){},error:function(){},debug:function(){}};")
	timer := time.AfterFunc(2*time.Second, func() { vm.Interrupt("script timeout") })
	defer timer.Stop()
	if _, err := vm.RunString(script); err != nil {
		return nil, err
	}
	main, ok := goja.AssertFunction(vm.Get("main"))
	if !ok {
		return nil, fmt.Errorf("script must define function main(config)")
	}
	// Round-trip through JSON so the script sees plain objects.
	b, _ := json.Marshal(root)
	vm.Set("__configJSON", string(b))
	plain, err := vm.RunString("JSON.parse(__configJSON)")
	if err != nil {
		return nil, err
	}
	res, err := main(goja.Undefined(), plain, vm.ToValue("OmniLink"))
	if err != nil {
		return nil, err
	}
	// Serialize in JS so arrays/objects convert cleanly.
	vm.Set("__result", res)
	sv, err := vm.RunString("JSON.stringify(__result)")
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(sv.String()), &out); err != nil || out == nil {
		return nil, fmt.Errorf("main(config) must return the config object")
	}
	return out, nil
}
