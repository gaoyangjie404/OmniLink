package daemon

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/api"
)

// OmniLink: mihomo's GEOIP/GEOSITE rules need geoip.dat and
// geosite.dat in <home>/mihomo. mihomo would download them silently
// on first start; instead the app offers an explicit download (a
// banner when switching cores, and a row in Settings), so the person
// sees the progress and a failure never takes the proxy down. The
// URLs are mihomo's own geodata defaults (MetaCubeX/meta-rules-dat).

var geoFiles = []struct{ name, url string }{
	{"geoip.dat", "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.dat"},
	{"geosite.dat", "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geosite.dat"},
}

// geoState is the in-flight (or last) geo download.
type geoState struct {
	mu          sync.Mutex
	downloading bool
	done, total int64
	err         string
}

func (s *Service) geoDir() string { return filepath.Join(s.home, "mihomo") }

// geoStat stats a geo database, accepting mihomo's own capitalised
// file names (GeoIP.dat, GeoSite.dat) as well as the lowercase names
// this app downloads, on case-sensitive filesystems too.
func (s *Service) geoStat(name string) (os.FileInfo, error) {
	info, err := os.Stat(filepath.Join(s.geoDir(), name))
	if err == nil {
		return info, nil
	}
	entries, derr := os.ReadDir(s.geoDir())
	if derr != nil {
		return nil, err
	}
	for _, e := range entries {
		if strings.EqualFold(e.Name(), name) {
			return e.Info()
		}
	}
	return nil, err
}

// GeoData is GET /v1/core/geo.
func (s *Service) GeoData() api.GeoDataStatus {
	out := api.GeoDataStatus{Installed: true}
	for _, f := range geoFiles {
		info, err := s.geoStat(f.name)
		if err != nil || info.Size() == 0 {
			out.Installed = false
			continue
		}
		if out.UpdatedAt == nil || info.ModTime().Before(*out.UpdatedAt) {
			t := info.ModTime()
			out.UpdatedAt = &t
		}
	}
	s.geo.mu.Lock()
	out.Downloading, out.Done, out.Total, out.Error = s.geo.downloading, s.geo.done, s.geo.total, s.geo.err
	s.geo.mu.Unlock()
	return out
}

// DownloadGeoData is POST /v1/core/geo/download: it starts the
// download in the background (a second call while one runs is a
// no-op) and returns the current status for the app to poll.
func (s *Service) DownloadGeoData() api.GeoDataStatus {
	s.geo.mu.Lock()
	if s.geo.downloading {
		s.geo.mu.Unlock()
		return s.GeoData()
	}
	s.geo.downloading, s.geo.done, s.geo.total, s.geo.err = true, 0, 0, ""
	s.geo.mu.Unlock()
	go s.downloadGeo()
	return s.GeoData()
}

func (s *Service) downloadGeo() {
	err := s.fetchGeoFiles()
	s.geo.mu.Lock()
	s.geo.downloading = false
	if err != nil {
		s.geo.err = err.Error()
	}
	s.geo.mu.Unlock()
	if err != nil {
		s.event("core", "geo database download failed: %v", err)
	} else {
		s.event("core", "geo databases downloaded")
	}
}

func (s *Service) fetchGeoFiles() error {
	if err := os.MkdirAll(s.geoDir(), 0o700); err != nil {
		return err
	}
	for _, f := range geoFiles {
		if err := s.fetchGeoFile(f.name, f.url); err != nil {
			return fmt.Errorf("%s: %w", f.name, err)
		}
	}
	return nil
}

// fetchGeoFile downloads one file to a temp name and renames it into
// place, so a failed download never leaves a truncated database. It
// tries a direct connection first, then the running core's proxy
// port (GitHub is often unreachable direct where mihomo is used).
func (s *Service) fetchGeoFile(name, rawURL string) error {
	var lastErr error
	for _, client := range s.geoClients() {
		err := s.fetchGeoWith(client, name, rawURL)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	return lastErr
}

func (s *Service) geoClients() []*http.Client {
	clients := []*http.Client{{Timeout: 5 * time.Minute}}
	s.mu.Lock()
	listen, running := "", false
	if s.prof != nil {
		listen, running = s.prof.Listen, s.activeCore().Running()
	}
	s.mu.Unlock()
	if running && listen != "" {
		if proxyURL, err := url.Parse("http://" + listen); err == nil {
			clients = append(clients, &http.Client{
				Timeout:   5 * time.Minute,
				Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
			})
		}
	}
	return clients
}

func (s *Service) fetchGeoWith(client *http.Client, name, rawURL string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	s.geo.mu.Lock()
	if resp.ContentLength > 0 {
		s.geo.total += resp.ContentLength
	}
	s.geo.mu.Unlock()
	tmp := filepath.Join(s.geoDir(), name+".tmp")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, &geoProgress{s: s, r: resp.Body})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(s.geoDir(), name))
}

type geoProgress struct {
	s *Service
	r io.Reader
}

func (p *geoProgress) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.s.geo.mu.Lock()
		p.s.geo.done += int64(n)
		p.s.geo.mu.Unlock()
	}
	return n, err
}
