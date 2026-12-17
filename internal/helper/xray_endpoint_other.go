//go:build !linux || android

package helper

import "context"

// Windows, macOS and mobile must not execute the ordinary user's Xray binary
// with elevated privileges. No system Xray endpoint is served there.
func newSystemXrayFilter(context.Context, Options, *engineGate) *filtered { return nil }
