package remote

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const maxWorkerManifest = 64 << 10
const maxWorkerBinary = 256 << 20

// Both fields are encoded as base64; the signature is over the exact payload.
type workerEnvelope struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

type workerRelease struct {
	Engine   string `json:"engine"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Protocol int    `json:"protocol"`
	Sequence uint64 `json:"sequence"`
	URL      string `json:"url"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

func validWorkerURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Fragment == ""
}

func verifyWorkerRelease(raw []byte, key ed25519.PublicKey, name string) (v workerRelease, err error) {
	var envelope workerEnvelope
	if len(raw) > maxWorkerManifest || json.Unmarshal(raw, &envelope) != nil ||
		len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, envelope.Payload, envelope.Signature) {
		return v, errors.New("invalid core release signature")
	}
	if err = json.Unmarshal(envelope.Payload, &v); err != nil {
		return v, err
	}
	hash, err := hex.DecodeString(v.SHA256)
	if err != nil || len(hash) != sha256.Size || hex.EncodeToString(hash) != v.SHA256 ||
		v.Engine != name || v.OS != runtime.GOOS || v.Arch != runtime.GOARCH ||
		v.Protocol != processProtocol || v.Sequence == 0 || v.Size <= 0 || v.Size > maxWorkerBinary || !validWorkerURL(v.URL) {
		return v, errors.New("core release does not match this engine, platform or protocol")
	}
	return v, nil
}

type workerCandidate struct {
	release workerRelease
	raw     []byte
	path    string
}

type workerUpdates struct {
	dir, name string
	key       ed25519.PublicKey
	// Snapshot at launch: a download cannot unexpectedly replace a live session.
	pending, good, previous *workerCandidate
}

func (p *Process) EnableUpdates(dir, feed, keyHex string) {
	feed = strings.NewReplacer("{os}", runtime.GOOS, "{arch}", runtime.GOARCH).Replace(feed)
	if !ordinaryUser() || !filepath.IsAbs(dir) || !validWorkerURL(feed) {
		return
	}
	key, err := hex.DecodeString(keyHex)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return
	}
	u := &workerUpdates{dir: dir, name: p.name, key: key}
	u.good = u.load("good.json")
	u.previous = u.load("previous.json")
	u.pending = u.load("pending.json")
	p.updates = u
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		// A failed optional check cannot affect the running or bundled core.
		_ = u.stage(ctx, feed)
	}()
}
func (u *workerUpdates) load(marker string) *workerCandidate {
	f, err := os.Open(filepath.Join(u.dir, marker))
	if err != nil {
		return nil
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxWorkerManifest+1))
	if err != nil {
		return nil
	}
	rel, err := verifyWorkerRelease(raw, u.key, u.name)
	if err != nil {
		return nil
	}
	c := &workerCandidate{release: rel, raw: raw, path: filepath.Join(u.dir, "core-"+rel.SHA256+".exe")}
	if !c.check() {
		return nil
	}
	return c
}
func (c *workerCandidate) check() bool {
	f, err := os.Open(c.path)
	if err != nil {
		return false
	}
	defer f.Close()
	return c.verify(f, nil) == nil
}
func (c *workerCandidate) verify(r io.Reader, w io.Writer) error {
	h := sha256.New()
	var dest io.Writer = h
	if w != nil {
		dest = io.MultiWriter(w, h)
	}
	n, err := io.Copy(dest, io.LimitReader(r, c.release.Size+1))
	if err != nil {
		return err
	}
	if n != c.release.Size || hex.EncodeToString(h.Sum(nil)) != c.release.SHA256 {
		return errors.New("core executable has the wrong size or digest")
	}
	return nil
}
func stageWorkerFile(dir, path string, mode os.FileMode, write func(io.Writer) error) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "download-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = write(f)
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func (u *workerUpdates) mark(marker string, raw []byte) error {
	return stageWorkerFile(u.dir, filepath.Join(u.dir, marker), 0600, func(w io.Writer) error {
		_, err := io.Copy(w, bytes.NewReader(raw))
		return err
	})
}
func (u *workerUpdates) accept(c *workerCandidate) {
	if u.good != nil && u.good.path == c.path {
		return
	}
	if u.good != nil && u.good.check() {
		if err := u.mark("previous.json", u.good.raw); err != nil {
			return
		}
	}
	_ = u.mark("good.json", c.raw)
}
func (u *workerUpdates) stage(ctx context.Context, feed string) error {
	client := &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !validWorkerURL(r.URL.String()) {
			return errors.New("invalid core update redirect")
		}
		return nil
	}}
	get := func(raw string) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return nil, err
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if res.StatusCode != http.StatusOK {
			_ = res.Body.Close()
			return nil, fmt.Errorf("core update: HTTP %d", res.StatusCode)
		}
		return res.Body, nil
	}
	body, err := get(feed)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(body, maxWorkerManifest+1))
	_ = body.Close()
	if err != nil {
		return err
	}
	rel, err := verifyWorkerRelease(raw, u.key, u.name)
	if err != nil {
		return err
	}
	for _, existing := range []*workerCandidate{u.good, u.pending} {
		if existing != nil && rel.Sequence <= existing.release.Sequence {
			return nil
		}
	}
	c := &workerCandidate{release: rel, raw: raw, path: filepath.Join(u.dir, "core-"+rel.SHA256+".exe")}
	if !c.check() {
		binary, err := get(rel.URL)
		if err != nil {
			return err
		}
		defer binary.Close()
		if err := stageWorkerFile(u.dir, c.path, 0700, func(w io.Writer) error { return c.verify(binary, w) }); err != nil {
			return err
		}
	}
	return u.mark("pending.json", raw)
}
