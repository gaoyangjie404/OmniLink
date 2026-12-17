//go:build linux && !android

package cli

import (
	"context"
	"encoding/json"

	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/dual"
	"github.com/chenhg5/linker/internal/core/remote"
	"github.com/chenhg5/linker/internal/helper"
	"github.com/chenhg5/linker/internal/helperrev"
)

type xrayDaemonCore struct {
	*dual.Core
	tun *remote.Client
}

func wrapXrayTUN(local core.Core, label string) core.Core {
	if label != helper.Label {
		return local
	}
	tun := remote.DialXrayTUN(helper.PathsFor(label).Socket)
	return &xrayDaemonCore{Core: dual.New(local, tun), tun: tun}
}

func (*xrayDaemonCore) SupportsXrayTUN() bool { return true }

func (c *xrayDaemonCore) XrayTUNReady(ctx context.Context) bool {
	rev, err := c.tun.HelperRevisionContext(ctx)
	return err == nil && rev == helperrev.Revision
}

func (c *xrayDaemonCore) Available() error {
	if local, ok := c.Local.(interface{ Available() error }); ok {
		return local.Available()
	}
	return nil
}

func (c *xrayDaemonCore) CheckRules(b []byte) ([]string, error) {
	var cfg struct{ Inbounds []struct{ Protocol string } }
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil, err
	}
	for _, i := range cfg.Inbounds {
		if i.Protocol == "tun" {
			return nil, c.tun.Check(b)
		}
	}
	return c.Core.CheckRules(b)
}
