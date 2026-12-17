//go:build !linux || android

package cli

import "github.com/chenhg5/linker/internal/core"

func wrapXrayTUN(local core.Core, _ string) core.Core { return local }
