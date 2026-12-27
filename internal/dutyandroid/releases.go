package dutyandroid

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

const (
	releaseRoot   = "https://chat.qianxunjuhe.com/desktop/releases/"
	maxAPKBytes   = 100 << 20
	releaseSigner = "29ea73702ffc564f0357226b4ba1657c1ffdc201a89535411bef4229766a86a8"
)

//go:embed release-public.pem
var releasePublic []byte

var (
	releaseVersion    = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]?)\.(0|[1-9][0-9]?)$`)
	errInvalidRelease = errors.New("更新签名、文件或版本不符合要求，已停止安装")
	errUnavailable    = errors.New("暂时无法获取更新，请稍后重试")
	releaseHTTP       = &http.Client{
		Timeout:       2 * time.Minute,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

type releaseInfo struct {
	Package, Platform, ABI, Version, File, SHA256, Signer string
	VersionCode                                           int
	Size                                                  int64
}

// Release is constructed only after checking the signed manifest.
type Release struct{ info releaseInfo }

func (u *Release) Version() string    { return u.info.Version }
func (u *Release) Megabytes() float64 { return float64(u.info.Size) / (1024 * 1024) }

func code(v string) int {
	parts := releaseVersion.FindStringSubmatch(v)
	if parts == nil {
		return -1
	}
	n := 0
	for _, part := range parts[1:] {
		p, _ := strconv.Atoi(part)
		n = n*100 + p
	}
	return n
}

func verifyRelease(raw []byte, installed string, key *rsa.PublicKey) (*Release, error) {
	var env struct{ Payload, Signature []byte }
	if json.Unmarshal(raw, &env) != nil || len(env.Payload) == 0 || key == nil {
		return nil, errInvalidRelease
	}
	digest := sha256.Sum256(env.Payload)
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], env.Signature) != nil {
		return nil, errInvalidRelease
	}
	var r releaseInfo
	dec := json.NewDecoder(bytes.NewReader(env.Payload))
	dec.DisallowUnknownFields()
	if dec.Decode(&r) != nil || dec.Decode(&struct{}{}) != io.EOF {
		return nil, errInvalidRelease
	}
	sum, err := hex.DecodeString(r.SHA256)
	current := code(installed)
	if err != nil || len(sum) != sha256.Size || r.Signer != releaseSigner || r.Package != "com.qianxunjuhe.desk" ||
		r.Platform != "android" || r.ABI != "arm64-v8a" || r.Size <= 0 || r.Size > maxAPKBytes ||
		current <= 0 || r.VersionCode != code(r.Version) || r.VersionCode < current ||
		r.File != "QianxunDesk-"+r.Version+"-android-arm64.apk" {
		return nil, errInvalidRelease
	}
	if current == r.VersionCode {
		return nil, nil
	}
	return &Release{info: r}, nil
}

func fetch(ctx context.Context, file string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseRoot+file, nil)
	if err != nil {
		return nil, errInvalidRelease
	}
	// Never forward login credentials, cookies or customer identity to the release endpoint.
	resp, err := releaseHTTP.Do(req)
	if err != nil {
		return nil, errUnavailable
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound && file == "android.json" {
			return nil, errors.New("尚未发布安卓更新清单")
		}
		return nil, errUnavailable
	}
	return resp.Body, nil
}

func CheckUpdate(ctx context.Context, installed string) (*Release, error) {
	pub, _ := pem.Decode(releasePublic)
	if pub == nil {
		return nil, errInvalidRelease
	}
	parsed, err := x509.ParsePKIXPublicKey(pub.Bytes)
	if err != nil {
		return nil, errInvalidRelease
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errInvalidRelease
	}
	body, err := fetch(ctx, "android.json")
	if err != nil {
		return nil, err
	}
	defer body.Close()
	raw, err := io.ReadAll(io.LimitReader(body, 16385))
	if err != nil {
		return nil, errUnavailable
	}
	if len(raw) > 16384 {
		return nil, errInvalidRelease
	}
	return verifyRelease(raw, installed, key)
}

func (u *Release) verifyDownload(dst io.Writer, src io.Reader) error {
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(src, u.info.Size+1))
	if err != nil {
		return errUnavailable
	}
	if n != u.info.Size || fmt.Sprintf("%x", h.Sum(nil)) != u.info.SHA256 {
		return errInvalidRelease
	}
	return nil
}
