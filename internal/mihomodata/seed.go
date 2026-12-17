// Package mihomodata initializes an ordinary user's cache from bundled data.
package mihomodata

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var files = [...]string{"geoip.dat", "geosite.dat", "Country.mmdb", "ASN.mmdb"}

// Seed copies only known databases and never replaces existing files.
func Seed(home, resources string) error {
	if _, err := os.Stat(resources); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	dest := filepath.Join(home, "mihomo")
	if err := os.MkdirAll(dest, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		return err
	}
	var failures []error
	for _, name := range files {
		exists := false
		for _, e := range entries {
			if strings.EqualFold(e.Name(), name) {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		if err := copyNew(filepath.Join(resources, name), dest, name); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", name, err))
		}
	}
	return errors.Join(failures...)
}

func copyNew(src, dir, name string) error {
	info, err := os.Lstat(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 256<<20 {
		return errors.New("invalid bundled database")
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(dir, ".geo-seed-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, io.LimitReader(in, info.Size()+1))
	if err == nil && n != info.Size() {
		err = errors.New("bundled database changed while being read")
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	// Publish only a complete file and never replace a concurrent download.
	err = os.Link(tmp.Name(), filepath.Join(dir, name))
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	return err
}
