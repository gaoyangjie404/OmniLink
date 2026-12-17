package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/backup"
	"github.com/chenhg5/linker/internal/profile"
	"io"
	"net/http"
	"time"
)

func profileCommands() []*Command {
	return []*Command{
		{
			Noun: "profile", Verb: "backup", Summary: "export a configuration file (0600), without credentials or URLs unless explicitly included", DryRun: true,
			Flags: []FlagSpec{
				{Name: "file", Kind: KindString, Usage: "new export path (default: timestamped filename); never stdout"},
				{Name: "include-secrets", Kind: KindBool, Usage: "include credentials and URLs (a sensitive file: encrypt it with a passphrase)"},
				{Name: "backup", Kind: KindString, Usage: "export a stored recovery point instead of current config"},
				{Name: "passphrase", Kind: KindString, Usage: "- reads a passphrase from stdin (at least 8 characters) and encrypts the file with it (.linker-backup.enc)"},
				{Name: "passphrase-file", Kind: KindString, Usage: "read the encryption passphrase from this file's first line"},
				{Name: "saved-passphrase", Kind: KindBool, Usage: "encrypt with the saved backup passphrase (linker webdav set --passphrase-file)"},
			},
			Example: "linker profile backup --include-secrets --passphrase-file ~/.linker-pass",
			Run:     exportProfileBackup,
			Human: func(w io.Writer, v any) {
				r := v.(map[string]any)
				fmt.Fprintf(w, "backup file: %s (includes_secrets=%v, encrypted=%v, dry_run=%v)\n", r["file"], r["includes_secrets"], r["encrypted"], r["dry_run"])
				if warn, ok := r["warning"]; ok {
					fmt.Fprintln(w, warn)
				}
			},
		},
		{
			Noun: "profile", Verb: "list-backups", Aliases: []string{"profile backups"}, Summary: "list the last ten local full recovery points; no credential contents",
			Run: get[api.BackupList]("/v1/profile/backups"),
			Human: func(w io.Writer, v any) {
				for _, b := range v.(api.BackupList).Backups {
					fmt.Fprintf(w, "%s  %s  %s\n", b.ID, b.CreatedAt.Local().Format(time.RFC3339), b.Reason)
				}
			},
		},
		{
			Noun: "profile", Verb: "checkpoint", Summary: "save a recovery point of the configuration now, before a change you may want to undo (Linker keeps the latest ten)",
			Flags:   []FlagSpec{{Name: "reason", Kind: KindString, Usage: "why, shown in profile list-backups"}},
			Example: `linker profile checkpoint --reason "before routing ChatGPT through US"`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[backup.Info](ctx, e, http.MethodPost, "/v1/profile/checkpoint", api.Checkpoint{Reason: e.Str("reason")})
			},
		},
		{
			Noun: "profile", Verb: "restore", Summary: "preview a file or recovery point; apply only a previously reviewed preview", DryRun: true,
			Flags: []FlagSpec{{Name: "file", Kind: KindString, Usage: "backup file to preview"}, {Name: "backup", Kind: KindString, Usage: "local recovery-point ID to preview"}, {Name: "apply", Kind: KindBool, Usage: "apply the reviewed preview, saving a full recovery point first"}, {Name: "preview", Kind: KindString, Usage: "preview ID from the first restore call; expires after ten minutes"}, {Name: "expect-revision", Kind: KindString, Usage: "with --backup: refuse unless the profile is still at this revision (undoing one change without undoing later ones)"},
				{Name: "passphrase", Kind: KindString, Usage: "with --file: - reads the passphrase of an encrypted backup from stdin (default: the saved one)"},
				{Name: "passphrase-file", Kind: KindString, Usage: "with --file: read the passphrase from this file's first line"}},
			Run: restoreProfileBackup, Human: humanRestoreBackup,
		},
		{
			Noun: "profile", Verb: "get", Aliases: []string{"profile show"}, Summary: "print the profile YAML and its revision (secrets hidden unless --secrets)",
			Flags: []FlagSpec{{Name: "secrets", Kind: KindBool, Usage: "include node passwords, UUIDs, keys and subscription URLs"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				path := "/v1/profile"
				if e.Bool("secrets") {
					path += "?secrets=true"
				}
				return do[api.Profile](ctx, e, http.MethodGet, path, nil)
			},
			Human: func(w io.Writer, v any) {
				p := v.(api.Profile)
				fmt.Fprintf(w, "# revision %s\n", p.Revision)
				if p.SecretsHidden {
					fmt.Fprintln(w, "# secrets are hidden (***); profile put keeps the saved ones. --secrets shows them")
				}
				fmt.Fprint(w, p.YAML)
			},
		},
		{
			Noun: "profile", Verb: "detect", Summary: "find other proxy applications' local configurations (metadata only, read-only)",
			Run: get[api.ProfileDetection]("/v1/profile/detect"), Human: humanDetectedProfiles,
		},
		{
			Noun: "profile", Verb: "migrate", Summary: "import a detected configuration ID, saving a recovery point first", DryRun: true,
			Flags: []FlagSpec{{Name: "from", Kind: KindString, Required: true, Usage: "configuration ID from profile detect; paths are not accepted"}, {Name: "preview", Kind: KindString, Usage: "optional preview ID from an earlier dry run; verifies the source has not changed"}, {Name: "override", Kind: KindStrings, Usage: "take this setting from the config instead of keeping this computer's: mode, test_url, dns.direct, dns.hosts, dns.policy, fake_ip_filter or listeners (repeatable or comma-separated; listed in the result's settings)", Enum: profile.LocalKeys}},
			Run:   migrateProfile, Human: humanMigratedProfile,
		},
		{
			Noun: "profile", Verb: "set", Summary: "replace the profile from a YAML file", DryRun: true,
			Flags: []FlagSpec{
				{Name: "file", Kind: KindString, Required: true, Usage: "profile YAML, - for stdin"},
				{Name: "revision", Kind: KindString, Usage: "fail unless the current revision matches (from `profile get`)"},
			},
			Run: func(ctx context.Context, e *Env) (any, error) {
				text, err := readInput(e, "file", "")
				if err != nil {
					return nil, err
				}
				return do[api.Change](ctx, e, http.MethodPut, "/v1/profile", api.Profile{YAML: text, Revision: e.Str("revision"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "profile", Verb: "check", Summary: "validate the current profile, or a YAML file",
			Flags: []FlagSpec{{Name: "file", Kind: KindString, Usage: "profile YAML to check instead, - for stdin"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				text := ""
				if e.Str("file") != "" {
					var err error
					if text, err = readInput(e, "file", ""); err != nil {
						return nil, err
					}
				}
				return do[api.Change](ctx, e, http.MethodPost, "/v1/profile/check", api.Profile{YAML: text})
			},
			Human: humanChange,
		},
		{
			Noun: "profile", Verb: "compile", Summary: "print the config the profile compiles to for the selected core (contains secrets): sing-box or Xray JSON, or Mihomo YAML as a JSON string when core is mihomo",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[json.RawMessage](ctx, e, http.MethodGet, "/v1/profile/compiled", nil)
			},
		},
		{
			Noun: "profile", Verb: "import-surge", DryRun: true,
			Summary: "replace proxies, groups and rules with a converted Surge config; this computer's settings (mode, test URL, DNS, listen, ...) are kept unless --override names them",
			Flags:   []FlagSpec{{Name: "file", Kind: KindString, Required: true, Usage: "Surge .conf, - for stdin"}, {Name: "override", Kind: KindStrings, Usage: "take this setting from the config instead of keeping this computer's: mode, test_url, dns.direct, dns.hosts, dns.policy, fake_ip_filter or listeners (repeatable or comma-separated; listed in the result's settings)", Enum: profile.LocalKeys}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				text, err := readInput(e, "file", "")
				if err != nil {
					return nil, err
				}
				return do[api.SurgeImportResult](ctx, e, http.MethodPost, "/v1/profile/import-surge", api.SurgeImport{Conf: text, DryRun: dry(e), Override: overrides(e)})
			},
			Human: func(w io.Writer, v any) {
				r := v.(api.SurgeImportResult)
				humanChange(w, r.Change)
				fmt.Fprintf(w, "%d proxies, %d groups, %d rules\n", r.Proxies, r.Groups, r.Rules)
				for _, d := range r.Dropped {
					fmt.Fprintf(w, "dropped %s: %s\n", d.Item, d.Reason)
				}
				humanImportSettings(w, r.Settings)
			},
		},
		{
			Noun: "profile", Verb: "import-clash", DryRun: true,
			Summary: "replace proxies, groups and rules with a converted Clash/mihomo config; this computer's settings (mode, test URL, DNS, listen, ...) are kept unless --override names them",
			Flags:   []FlagSpec{{Name: "file", Kind: KindString, Required: true, Usage: "Clash YAML, - for stdin"}, {Name: "override", Kind: KindStrings, Usage: "take this setting from the config instead of keeping this computer's: mode, test_url, dns.direct, dns.hosts, dns.policy, fake_ip_filter or listeners (repeatable or comma-separated; listed in the result's settings)", Enum: profile.LocalKeys}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				text, err := readInput(e, "file", "")
				if err != nil {
					return nil, err
				}
				return do[api.ClashImportResult](ctx, e, http.MethodPost, "/v1/profile/import-clash", api.ClashImport{YAML: text, DryRun: dry(e), Override: overrides(e)})
			},
			Human: func(w io.Writer, v any) {
				r := v.(api.ClashImportResult)
				humanChange(w, r.Change)
				fmt.Fprintf(w, "%d proxies, %d groups, %d rules\n", r.Proxies, r.Groups, r.Rules)
				for _, d := range r.Dropped {
					fmt.Fprintf(w, "dropped %s: %s\n", d.Item, d.Reason)
				}
				humanImportSettings(w, r.Settings)
			},
		},
	}
}
