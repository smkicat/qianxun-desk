package dutyandroid

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// Install downloads only the verified release selected by the user. Android
// checks the archive again and presents its own installation confirmation.
func (u *Release) Install(ctx context.Context) error {
	if u == nil || u.info.VersionCode <= 0 {
		return errInvalidRelease
	}
	if err := native.Call(ctx, "permitInstall", nil, nil); err != nil {
		return err
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return errors.New("无法访问应用缓存")
	}
	body, err := fetch(ctx, u.info.File)
	if err != nil {
		return err
	}
	defer body.Close()
	tmp, err := os.CreateTemp(dir, "desk-*.part")
	if err != nil {
		return errors.New("无法保存安装包，请检查存储空间")
	}
	defer os.Remove(tmp.Name())
	err = u.verifyDownload(tmp, body)
	closer := tmp.Close()
	if err != nil {
		return err
	}
	if closer != nil {
		return errUnavailable
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, "desk-update.apk")); err != nil {
		return errUnavailable
	}
	return native.Call(ctx, "install", map[string]any{
		"version": u.info.Version, "code": u.info.VersionCode, "signer": releaseSigner, "sha256": u.info.SHA256, "size": u.info.Size,
	}, nil)
}
