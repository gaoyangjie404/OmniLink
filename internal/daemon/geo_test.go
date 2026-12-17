package daemon

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGeoDataStatusAndDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("geo-data-" + r.URL.Path))
	}))
	defer srv.Close()
	old := geoFiles
	geoFiles = []struct{ name, url string }{
		{"geoip.dat", srv.URL + "/geoip.dat"},
		{"geosite.dat", srv.URL + "/geosite.dat"},
	}
	defer func() { geoFiles = old }()

	s := &Service{home: t.TempDir()}
	if st := s.GeoData(); st.Installed {
		t.Fatal("installed before download")
	}
	s.DownloadGeoData()
	deadline := time.Now().Add(10 * time.Second)
	for {
		st := s.GeoData()
		if !st.Downloading {
			if st.Error != "" {
				t.Fatalf("download error: %s", st.Error)
			}
			if !st.Installed || st.UpdatedAt == nil {
				t.Fatalf("not installed after download: %+v", st)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("download did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, name := range []string{"geoip.dat", "geosite.dat"} {
		if _, err := os.Stat(filepath.Join(s.home, "mihomo", name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGeoDownloadFailureKeepsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer srv.Close()
	old := geoFiles
	geoFiles = []struct{ name, url string }{{"geoip.dat", srv.URL + "/geoip.dat"}}
	defer func() { geoFiles = old }()

	s := &Service{home: t.TempDir()}
	s.fetchGeoFiles() //nolint:errcheck // direct call, error checked via status below
	if err := s.fetchGeoFiles(); err == nil {
		t.Fatal("expected failure")
	}
	if _, err := os.Stat(filepath.Join(s.home, "mihomo", "geoip.dat")); !os.IsNotExist(err) {
		t.Fatal("partial file left behind")
	}
}
