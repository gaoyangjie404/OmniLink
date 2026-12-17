package remote

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSignedWorkerManifest(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	artifact := workerRelease{Engine: "mihomo", OS: runtime.GOOS, Arch: runtime.GOARCH, Protocol: processProtocol, Sequence: 4, URL: "https://example.org/mihomo.exe", Size: 5, SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
	payload, _ := json.Marshal(artifact)
	raw, _ := json.Marshal(workerEnvelope{Payload: payload, Signature: ed25519.Sign(priv, payload)})
	if release, err := verifyWorkerRelease(raw, pub, "mihomo"); err != nil || release.Sequence != 4 {
		t.Fatalf("valid manifest: %v", err)
	}
	if _, err := verifyWorkerRelease(raw, pub, "sing-box"); err == nil {
		t.Fatal("accepted release for another engine")
	}
	altered := append([]byte(nil), payload...)
	altered[0] ^= 1
	raw, _ = json.Marshal(workerEnvelope{Payload: altered, Signature: ed25519.Sign(priv, payload)})
	if _, err := verifyWorkerRelease(raw, pub, "mihomo"); err == nil {
		t.Fatal("accepted modified payload")
	}
}

func TestWorkerFallsBackWhenSignedCandidateCannotStart(t *testing.T) {
	if !ordinaryUser() {
		t.Skip("requires ordinary process")
	}
	t.Setenv("OMNILINK_TEST_WORKER", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bad := []byte("this is not an executable")
	digest := sha256.Sum256(bad)
	path := filepath.Join(t.TempDir(), "candidate.exe")
	if err := os.WriteFile(path, bad, 0700); err != nil {
		t.Fatal(err)
	}
	p := NewProcess("test", exe, "-test.run=^TestProcessChild$")
	p.updates = &workerUpdates{dir: t.TempDir(), pending: &workerCandidate{path: path, release: workerRelease{Size: int64(len(bad)), SHA256: hex.EncodeToString(digest[:])}}}
	defer p.Stop()
	if err := p.Start(nil); err != nil || !p.Running() || !p.rejected[path] {
		t.Fatalf("bundled worker fallback failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(p.updates.dir, "good.json")); !os.IsNotExist(err) {
		t.Fatalf("bad release became good: %v", err)
	}
}
