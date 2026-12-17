//go:build linux && !android

package helper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/chenhg5/linker/internal/core/xray"
)

const (
	xrayTUNLink      = "omnilink-xray"
	xrayTUNDNS       = "172.31.255.2"
	xrayTUNProvision = "/usr/local/libexec/omnilink-xray/enable-tun"
	resolvectl       = "/usr/bin/resolvectl"
)

func safeRootPath(path string, directory bool) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	var chain []string
	for cur := path; ; cur = filepath.Dir(cur) {
		chain = append(chain, cur)
		if cur == "/" {
			break
		}
	}
	for i := len(chain) - 1; i >= 0; i-- {
		cur := chain[i]
		info, err := os.Lstat(cur)
		if err != nil {
			return false
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != 0 || info.Mode().Perm()&022 != 0 ||
			((cur == path && !directory) && !info.Mode().IsRegular()) ||
			((cur != path || directory) && !info.IsDir()) {
			return false
		}
	}
	return true
}

func newSystemXrayFilter(ctx context.Context, o Options, gate *engineGate) *filtered {
	// Only a separately administrator-provisioned Linux installation may
	// expose this endpoint. The desktop installer never creates the marker.
	paths := PathsFor(Label)
	if o.Dir != paths.Dir || o.Socket != paths.Socket ||
		!safeRootPath(xrayTUNProvision, false) || !safeRootPath(o.Dir, true) || !safeRootPath(resolvectl, false) {
		return nil
	}
	c := xray.NewSystemTUN()
	if c.Available() != nil {
		return nil
	}
	dir := filepath.Join(o.Dir, "xray-tun")
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil
	}
	if !safeRootPath(dir, true) {
		return nil
	}
	dns := &linuxXrayDNS{
		journal: filepath.Join(dir, "resolver.json"),
		link:    systemXrayLink,
		run:     func(args ...string) error { return runResolved(ctx, args...) },
	}
	if dns.run("status") != nil || dns.restore() != nil {
		return nil
	}
	return &filtered{
		Core: c, gate: gate, xrayDNS: dns, home: o.OwnerHome, dir: dir, ownerUID: o.OwnerUID,
		flush: o.flush,
		prepare: func(_ context.Context, b []byte) (preparedConfig, error) {
			buf, err := sanitizeXrayConfig(b)
			return preparedConfig{data: buf}, err
		},
	}
}

func runResolved(ctx context.Context, args ...string) error {
	// Exiting Helper must still be able to restore DNS. Bound each command
	// independently; never inherit the calling user's PATH or environment.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, resolvectl, args...)
	cmd.Env = []string{"LANG=C", "PATH=/usr/bin:/bin"}
	if err := cmd.Run(); err != nil {
		return errors.New("systemd-resolved did not apply the Xray link DNS operation")
	}
	return nil
}
func systemXrayLink() (int, error) {
	links, err := net.Interfaces()
	if err != nil {
		return 0, err
	}
	for _, l := range links {
		if l.Name == xrayTUNLink {
			return l.Index, nil
		}
	}
	return 0, nil
}

type linuxXrayDNS struct {
	journal string
	link    func() (int, error)
	run     func(...string) error
}

func (d *linuxXrayDNS) prepare() error {
	i, err := d.link()
	if err != nil || i != 0 {
		return errors.New("the Xray TUN interface is already present or cannot be checked")
	}
	return nil
}

type xrayDNSJournal struct {
	Interface string
	Index     int
}

func (d *linuxXrayDNS) point() error {
	i, err := d.link()
	if err != nil || i <= 0 {
		return errors.New("Xray TUN interface is missing")
	}
	record, _ := json.Marshal(xrayDNSJournal{Interface: xrayTUNLink, Index: i})
	// The containing directory is verified root-owned. Persist the
	// journal before changing either resolver property.
	f, err := os.CreateTemp(filepath.Dir(d.journal), "resolver-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, werr := f.Write(record)
	if err = errors.Join(werr, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), d.journal); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(d.journal))
	if err != nil {
		return err
	}
	if err = errors.Join(dir.Sync(), dir.Close()); err != nil {
		return err
	}
	link := strconv.Itoa(i)
	if err = d.run("dns", link, xrayTUNDNS); err != nil {
		return err
	}
	return d.run("domain", link, "~.")
}

func (d *linuxXrayDNS) restore() error {
	b, err := os.ReadFile(d.journal)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var j xrayDNSJournal
	if err := json.Unmarshal(b, &j); err != nil || j.Interface != xrayTUNLink || j.Index <= 0 {
		return errors.New("invalid Xray DNS recovery journal")
	}
	i, err := d.link()
	if err != nil {
		return err
	}
	if i == j.Index {
		if err = d.run("revert", strconv.Itoa(i)); err != nil {
			return fmt.Errorf("could not restore Xray link DNS: %w", err)
		}
	}
	// resolved removes DNS belonging to disappearing links. Never undo
	// another interface merely because it reused this name.
	return os.Remove(d.journal)
}
