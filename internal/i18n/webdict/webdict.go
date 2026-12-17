// Package webdict reads the app's dictionaries (web/src/i18n) so Go
// tests can check that every code the daemon sends has a text in each
// language, and that texts shown in two places say the same thing.
package webdict

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/chenhg5/linker/internal/i18n"
)

// Langs are the languages the web UI supports.
var Langs = []i18n.Lang{i18n.En, i18n.Zh, i18n.ZhTW}

var (
	starts = map[i18n.Lang]string{
		i18n.En:   "const en = {",
		i18n.Zh:   "const zh: Record<Key, string> = {",
		i18n.ZhTW: "const zhTW: Record<Key, string> = {",
	}
	entry = regexp.MustCompile(`(?m)^\s*"([^"]+)":\s*("(?:[^"\\]|\\.)*")`)
)

// Load reads web/src/i18n under root (the repository) and returns each
// language's dictionary, key to text.
func Load(root string) (map[i18n.Lang]map[string]string, error) {
	var src strings.Builder
	for _, name := range []string{"en.ts", "zh-CN.ts", "zh-TW.ts"} {
		b, err := os.ReadFile(filepath.Join(root, "web", "src", "i18n", name))
		if err != nil {
			return nil, err
		}
		src.Write(b)
		src.WriteByte('\n')
	}
	return Parse(src.String())
}

// Parse reads the dictionary declarations from TypeScript source.
func Parse(src string) (map[i18n.Lang]map[string]string, error) {
	out := map[i18n.Lang]map[string]string{}
	for _, l := range Langs {
		i := strings.Index(src, starts[l])
		if i < 0 {
			return nil, fmt.Errorf("web dictionary source has no %q", starts[l])
		}
		block := src[i+len(starts[l]):]
		end := strings.Index(block, "\n};")
		if end < 0 {
			return nil, fmt.Errorf("the %s dictionary does not end", l)
		}
		d := map[string]string{}
		for _, m := range entry.FindAllStringSubmatch(block[:end], -1) {
			text, err := strconv.Unquote(m[2])
			if err != nil {
				text = m[2] // a JS-only escape; the words and placeholders stay readable
			}
			d[m[1]] = text
		}
		out[l] = d
	}
	return out, nil
}
