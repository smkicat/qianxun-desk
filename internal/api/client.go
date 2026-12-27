// Package api owns authentication and transport for one workstation login.
package api

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const Origin = "https://chat.qianxunjuhe.com"
const maxFile = 32 << 20

var (
	ErrExpired     = errors.New("登录已失效，请重新登录")
	ErrOffline     = errors.New("连接失败，请检查网络后重试")
	ErrAccess      = errors.New("当前账号没有此权限")
	ErrInvalid     = errors.New("服务返回的数据无法识别")
	ErrUnsupported = errors.New("服务端尚未提供该功能")
)

type User struct {
	ID                                               int64
	Username, Nickname, Email, Avatar, AvatarAssetID string
	Roles                                            []string
}

type Profile struct {
	User               User
	Permissions, Roles []string
}

type Client struct {
	ctx           context.Context
	cancel        context.CancelFunc
	http          *http.Client
	origin, token string
	mu            sync.RWMutex
	profile       Profile
}

func newClient(origin, token string) *Client {
	ctx, cancel := context.WithCancel(context.Background())
	return &Client{ctx: ctx, cancel: cancel, origin: origin, token: token, http: &http.Client{
		Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 90 * time.Second},
	}}
}

// SignIn never persists passwords. Persist only the returned session in the OS vault if requested.
func SignIn(ctx context.Context, username, password string) (*Client, string, error) {
	return Gateway{}.SignIn(ctx, username, password)
}

// Gateway allows a trusted host application to supply its own HTTPS transport.
// Relative request paths always resolve against the fixed production origin.
type Gateway struct{ Transport http.RoundTripper }

func (g Gateway) SignIn(ctx context.Context, username, password string) (*Client, string, error) {
	c := newClient(Origin, "")
	if g.Transport != nil {
		c.http.Transport = g.Transport
	}
	var res struct {
		Profile
		AccessToken string
	}
	err := c.Do(ctx, "POST", "/api/auth/login", map[string]string{"username": strings.TrimSpace(username), "password": password}, &res)
	if err != nil || res.AccessToken == "" || res.User.ID <= 0 {
		c.Close()
		if err == nil {
			err = ErrInvalid
		}
		return nil, "", err
	}
	c.token = res.AccessToken
	c.profile = res.Profile
	return c, res.AccessToken, nil
}

func Restore(ctx context.Context, token string) (*Client, error) {
	if token == "" {
		return nil, ErrExpired
	}
	c := newClient(Origin, token)
	if err := c.ReloadProfile(ctx); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}
func (c *Client) ReloadProfile(ctx context.Context) error {
	var p Profile
	if err := c.Do(ctx, "GET", "/api/auth/profile", nil, &p); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if p.User.ID <= 0 || (c.profile.User.ID != 0 && c.profile.User.ID != p.User.ID) {
		c.cancel()
		return ErrExpired
	}
	c.profile = p
	return nil
}
func (c *Client) User() User    { c.mu.RLock(); defer c.mu.RUnlock(); return c.profile.User }
func (c *Client) UserID() int64 { return c.User().ID }
func (c *Client) Has(permission string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ctx.Err() == nil && (permission == "" || slices.Contains(c.profile.Roles, "super_admin") || slices.Contains(c.profile.User.Roles, "super_admin") || slices.Contains(c.profile.Permissions, permission))
}
func (c *Client) IsAdmin() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, r := range []string{"super_admin", "admin"} {
		if slices.Contains(c.profile.Roles, r) || slices.Contains(c.profile.User.Roles, r) {
			return true
		}
	}
	return false
}
func (c *Client) Context() context.Context { return c.ctx }
func (c *Client) Close()                   { c.cancel(); c.http.CloseIdleConnections() }
func (c *Client) Logout(ctx context.Context) error {
	defer c.Close()
	return c.Do(ctx, "POST", "/api/auth/logout", nil, nil)
}

func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	var data []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return ErrInvalid
		}
		data = b
	}
	return c.request(ctx, method, path, "application/json", data, out)
}

func (c *Client) Upload(ctx context.Context, path string, fields map[string]string, filename string, content []byte, out any) error {
	if len(content) == 0 || len(content) > 20<<20 {
		return errors.New("文件为空或超过 20 MB")
	}
	if strings.ContainsAny(filename, "\r\n") {
		return errors.New("文件名无效")
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return err
		}
	}
	f, err := w.CreateFormFile("file", filepath.Base(filename))
	if err != nil {
		return err
	}
	if _, err = f.Write(content); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	return c.request(ctx, "POST", path, w.FormDataContentType(), buf.Bytes(), out)
}

func (c *Client) fetch(ctx context.Context, method, path, ct string, data []byte, auth bool) ([]byte, int, error) {
	if c.ctx.Err() != nil {
		return nil, 0, ErrExpired
	}
	u, err := url.Parse(path)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, "\\") || u.Fragment != "" || auth && !strings.HasPrefix(u.Path, "/api/") {
		return nil, 0, ErrAccess
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(c.ctx, cancel)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, method, c.origin+path, bytes.NewReader(data))
	if err != nil {
		return nil, 0, ErrAccess
	}
	req.Header.Set("Accept-Language", "zh-CN")
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if auth && c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, ErrOffline
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxFile+1))
	if err != nil {
		return nil, resp.StatusCode, ErrOffline
	}
	if len(b) > maxFile {
		return nil, resp.StatusCode, errors.New("响应超过 32 MB，请缩小查询范围")
	}
	if resp.StatusCode == 401 && auth && c.token != "" {
		c.cancel()
		return nil, 401, ErrExpired
	}
	if resp.StatusCode == 403 {
		return nil, 403, ErrAccess
	}
	if resp.StatusCode == 404 {
		return nil, 404, ErrUnsupported
	}
	if resp.StatusCode == 429 {
		return nil, 429, errors.New("操作过于频繁，请稍候重试")
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, resp.StatusCode, ErrAccess
	}
	if resp.StatusCode >= 500 {
		return nil, resp.StatusCode, fmt.Errorf("服务暂时不可用 (%d)", resp.StatusCode)
	}
	return b, resp.StatusCode, nil
}
func (c *Client) request(ctx context.Context, method, path, ct string, data []byte, out any) error {
	b, status, err := c.fetch(ctx, method, path, ct, data, true)
	if err != nil {
		return err
	}
	var envelope struct {
		Success   bool
		ErrorCode int
		Message   string
		Data      json.RawMessage
	}
	if json.Unmarshal(b, &envelope) != nil {
		return ErrInvalid
	}
	if !envelope.Success || status >= 400 {
		if c.token != "" && (envelope.ErrorCode == 3000 || envelope.ErrorCode == 3002) {
			c.cancel()
			return ErrExpired
		}
		if envelope.ErrorCode == 3001 {
			return ErrAccess
		}
		if path == "/api/auth/login" {
			return errors.New("登录失败，请检查账号、密码和登录权限")
		}
		if envelope.Message != "" && len(envelope.Message) < 480 && !strings.Contains(envelope.Message, "://") && !strings.Contains(envelope.Message, "SQL") {
			return errors.New(envelope.Message)
		}
		return errors.New("操作未完成，请刷新后重试")
	}
	if out != nil && len(envelope.Data) > 0 {
		d := json.NewDecoder(bytes.NewReader(envelope.Data))
		if err = d.Decode(out); err != nil {
			return ErrInvalid
		}
	}
	return nil
}

func (c *Client) Download(ctx context.Context, path string) ([]byte, error) {
	b, status, err := c.fetch(ctx, "GET", path, "", nil, true)
	if err == nil && status != 200 {
		return nil, ErrAccess
	}
	return b, err
}

// Asset URLs are signed by AgentDesk. Never attach a staff credential to them.
func (c *Client) Asset(ctx context.Context, link string) ([]byte, error) {
	u, err := url.Parse(link)
	if err != nil || u.User != nil || u.Host != "" && (u.Scheme != "https" || "https://"+u.Host != c.origin) || u.Host == "" && !strings.HasPrefix(link, "/") {
		return nil, ErrAccess
	}
	b, status, err := c.fetch(ctx, "GET", u.RequestURI(), "", nil, false)
	if err == nil && status != 200 {
		return nil, ErrAccess
	}
	return b, err
}

func (c *Client) OpenSocket(platform string) (*websocket.Conn, error) {
	d := websocket.Dialer{Proxy: http.ProxyFromEnvironment, HandshakeTimeout: 10 * time.Second, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	uri := "wss" + strings.TrimPrefix(c.origin, "https") + "/api/ws/dashboard?terminalType=" + url.QueryEscape(platform)
	socket, resp, err := d.DialContext(c.ctx, uri, http.Header{"Authorization": {"Bearer " + c.token}, "Origin": {c.origin}})
	if err != nil {
		if resp != nil && resp.StatusCode == 401 {
			c.cancel()
			return nil, ErrExpired
		}
		return nil, ErrOffline
	}
	return socket, nil
}
