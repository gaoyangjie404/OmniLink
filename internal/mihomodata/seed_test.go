package mihomodata

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSeedGeoResourcesPreservesExisting(t *testing.T) {
	src, home := t.TempDir(), t.TempDir()
	fs := []string{"geoip.dat", "geosite.dat", "Country.mmdb", "ASN.mmdb"}
	for _, name := range fs {
		if err := os.WriteFile(filepath.Join(src, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	dest := filepath.Join(home, "mihomo")
	if err := os.MkdirAll(dest, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "GeoIP.dat"), []byte("user database"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "other.exe"), []byte("not data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Seed(home, src); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "GeoIP.dat")); err != nil || string(got) != "user database" {
		t.Fatalf("existing data changed %q %v", got, err)
	}
	if runtime.GOOS != "windows" {
		if _, err := os.Stat(filepath.Join(dest, "geoip.dat")); !os.IsNotExist(err) {
			t.Fatal("created a duplicate with different case")
		}
	}
	for _, name := range fs[1:] {
		if got, err := os.ReadFile(filepath.Join(dest, name)); err != nil || string(got) != name {
			t.Fatalf("missing %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "other.exe")); !os.IsNotExist(err) {
		t.Fatal("copied unexpected data")
	}
	if err := Seed(home, src); err != nil {
		t.Fatal(err)
	}
}

func TestSeedMissingResourcesKeepsNetworkFallback(t *testing.T) {
	if err := Seed(t.TempDir(), filepath.Join(t.TempDir(), "not-bundled")); err != nil {
		t.Fatal(err)
	}
}
