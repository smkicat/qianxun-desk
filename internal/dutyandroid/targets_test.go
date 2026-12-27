package dutyandroid

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestNotificationTargets(t *testing.T) {
	var targets notificationTargets
	first := targets.add(1)
	if first == "" || first != targets.add(1) {
		t.Fatal("same conversation must replace the outstanding notification")
	}
	if _, ok := targets.take("1"); ok {
		t.Fatal("untrusted conversation number accepted")
	}
	if chat, ok := targets.take(first); !ok || chat != 1 {
		t.Fatal("notification opened wrong conversation")
	}
	if _, ok := targets.take(first); ok {
		t.Fatal("click replayed")
	}
	cancelled := targets.add(2)
	if targets.remove(2) != cancelled {
		t.Fatal("wrong notification cancelled")
	}
	if _, ok := targets.take(cancelled); ok {
		t.Fatal("cancelled notification still opens")
	}
	old := targets.add(1)
	targets.reset()
	fresh := targets.add(1)
	if _, ok := targets.take(old); ok || fresh == old {
		t.Fatal("notification survived account change")
	}
	if chat, ok := targets.take(fresh); !ok || chat != 1 {
		t.Fatal("new session notification unavailable")
	}
}

func TestAndroidReleaseSafety(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("internal APK bytes")
	signed := func(r releaseInfo) []byte {
		payload, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(payload)
		signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(map[string][]byte{"payload": payload, "signature": signature})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	item := releaseInfo{
		Package: "com.qianxunjuhe.desk", Platform: "android", ABI: "arm64-v8a", Version: "0.1.1", VersionCode: 101, Signer: releaseSigner,
		File: "QianxunDesk-0.1.1-android-arm64.apk", Size: int64(len(content)), SHA256: fmt.Sprintf("%x", sha256.Sum256(content)),
	}
	raw := signed(item)
	upgrade, err := verifyRelease(raw, "0.1.0", &key.PublicKey)
	if err != nil || upgrade == nil {
		t.Fatal("rejected authorized update", err)
	}
	if same, err := verifyRelease(raw, "0.1.1", &key.PublicKey); err != nil || same != nil {
		t.Fatal("offered a reinstall")
	}
	if _, err := verifyRelease(raw, "0.1.2", &key.PublicKey); err == nil {
		t.Fatal("accepted a downgrade")
	}
	raw[len(raw)/2] ^= 1
	if _, err := verifyRelease(raw, "0.1.0", &key.PublicKey); err == nil {
		t.Fatal("accepted altered manifest")
	}
	for name, mutate := range map[string]func(*releaseInfo){
		"origin":      func(x *releaseInfo) { x.File = "https://example.org/other.apk" },
		"path":        func(x *releaseInfo) { x.File = "../other.apk" },
		"signer":      func(x *releaseInfo) { x.Signer = "unknown" },
		"platform":    func(x *releaseInfo) { x.Platform = "windows" },
		"abi":         func(x *releaseInfo) { x.ABI = "x86" },
		"package":     func(x *releaseInfo) { x.Package = "org.example.app" },
		"versionCode": func(x *releaseInfo) { x.VersionCode++ },
		"size":        func(x *releaseInfo) { x.Size = maxAPKBytes + 1 },
	} {
		t.Run(name, func(t *testing.T) {
			bad := item
			mutate(&bad)
			if _, err := verifyRelease(signed(bad), "0.1.0", &key.PublicKey); err == nil {
				t.Fatal("accepted invalid " + name)
			}
		})
	}
	if err := upgrade.verifyDownload(io.Discard, bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	for _, tampered := range [][]byte{content[1:], append(bytes.Clone(content), 1), bytes.Repeat([]byte{'x'}, len(content))} {
		if err := upgrade.verifyDownload(io.Discard, bytes.NewReader(tampered)); err == nil {
			t.Fatal("accepted wrong length or content")
		}
	}
}

func TestSignedAPKBundle(t *testing.T) {
	dir := os.Getenv("QX_ANDROID_BUNDLE")
	if dir == "" {
		t.Skip("set QX_ANDROID_BUNDLE to check an actual build")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "android.json"))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(releasePublic)
	if block == nil {
		t.Fatal("missing release public key")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	update, err := verifyRelease(raw, "0.0.1", pub.(*rsa.PublicKey))
	if err != nil || update == nil {
		t.Fatal("manifest rejected", err)
	}
	f, err := os.Open(filepath.Join(dir, update.info.File))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := update.verifyDownload(io.Discard, f); err != nil {
		t.Fatal(err)
	}
}
