package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Validate the release using only the public key. In addition to a content
// signature MyGo binds identity, OS/architecture and version in signature2.
func TestWindowsRelease(t *testing.T) {
	if os.Getenv("QX_VERIFY_PACKAGE") != "1" {
		t.Skip("Run from build-windows.ps1 after packaging")
	}
	dir := "build/windows-amd64"
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var cfg struct {
		Identifier, Version string
		Updates             struct{ PublicKey, URL string }
	}
	if err := json.Unmarshal(read("mygo.json"), &cfg); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Version, URL, Signature, Signature2 string
		Size                                int64
	}
	if err := json.Unmarshal(read(dir+"/update-windows-amd64.json"), &doc); err != nil {
		t.Fatal(err)
	}
	expected := fmt.Sprintf("qianxundesk-%s-windows-amd64.tar.gz", version)
	if cfg.Version != version || doc.Version != version || doc.URL != cfg.Updates.URL+"/"+expected || cfg.Identifier != "com.qianxunjuhe.desk" {
		t.Fatal("release identity mismatch")
	}
	pkg := read(filepath.Join(dir, expected))
	if int64(len(pkg)) != doc.Size {
		t.Fatal("archive size mismatch")
	}
	decode := func(s string) []byte {
		t.Helper()
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	pub := ed25519.PublicKey(decode(cfg.Updates.PublicKey))
	digest := sha256.Sum256(pkg)
	if !ed25519.Verify(pub, digest[:], decode(doc.Signature)) {
		t.Fatal("invalid archive signature")
	}
	valid := func(target, revision string, sum [32]byte) bool {
		statement := fmt.Sprintf("mygo-update-file-2\napp %s\nkind archive\ntarget %s\nversion %s\nfrom \nsha256 %x\n", cfg.Identifier, target, revision, sum)
		return ed25519.Verify(pub, []byte(statement), decode(doc.Signature2))
	}
	if !valid("windows-amd64", version, digest) || valid("android-arm64", version, digest) || valid("windows-amd64", "0.0.1", digest) {
		t.Fatal("platform/version signature mismatch")
	}
	zip, err := gzip.NewReader(bytes.NewReader(pkg))
	if err != nil {
		t.Fatal(err)
	}
	defer zip.Close()
	tr := tar.NewReader(zip)
	found := false
	for {
		f, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		if filepath.Base(f.Name) != "QianxunDesk.exe" {
			continue
		}
		exe, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(exe, read(dir+"/QianxunDesk.exe")) {
			t.Fatal("signed program does not match output")
		}
		found = true
	}
	if !found {
		t.Fatal("signed archive missing executable")
	}
	pkg[64] ^= 1
	if valid("windows-amd64", version, sha256.Sum256(pkg)) {
		t.Fatal("modified archive was accepted")
	}
}
