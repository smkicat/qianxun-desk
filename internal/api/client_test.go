package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOperatorSessionBoundary(t *testing.T) {
	var called atomic.Int32
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called.Add(1)
		if r.Header.Get("Authorization") != "Bearer test-session" {
			t.Error("missing auth")
		}
		switch r.URL.Path {
		case "/api/dashboard/redirect":
			http.Redirect(w, r, "https://outside.invalid/", http.StatusTemporaryRedirect)
		case "/api/auth/profile":
			_, _ = w.Write([]byte(`{"success":true,"data":{"user":{"id":57},"permissions":["conversation.view"]}}`))
		case "/api/dashboard/denied":
			_, _ = w.Write([]byte(`{"success":false,"errorCode":3001}`))
		default:
			_, _ = w.Write([]byte(`{"success":false,"errorCode":3002}`))
		}
	}))
	defer origin.Close()
	c := newClient(origin.URL, "test-session")
	c.http.Transport = origin.Client().Transport
	defer c.Close()
	ctx := context.Background()
	if err := c.ReloadProfile(ctx); err != nil || c.UserID() != 57 || !c.Has("conversation.view") || c.IsAdmin() {
		t.Fatal("invalid profile", err)
	}
	for _, endpoint := range []string{"https://outside.invalid/", "//outside.invalid/export", "http://outside.invalid/api/", "/private/", "/api/\\outside"} {
		if _, err := c.Download(ctx, endpoint); !errors.Is(err, ErrAccess) {
			t.Errorf("unexpected external fetch accepted: %s %v", endpoint, err)
		}
	}
	if called.Load() != 1 {
		t.Fatal("blocked requests left the transport")
	}
	if _, err := c.Download(ctx, "/api/dashboard/redirect"); !errors.Is(err, ErrAccess) {
		t.Fatal("redirect was not rejected")
	}
	if err := c.Do(ctx, "GET", "/api/dashboard/denied", nil, nil); !errors.Is(err, ErrAccess) || c.Context().Err() != nil {
		t.Fatal("permission denial must preserve login")
	}
	if err := c.Do(ctx, "GET", "/api/dashboard/conversations", nil, nil); !errors.Is(err, ErrExpired) || c.Context().Err() == nil {
		t.Fatal("expired credential did not invalidate local session")
	}
	if err := c.Do(ctx, "GET", "/api/dashboard/denied", nil, nil); !errors.Is(err, ErrExpired) || called.Load() != 4 {
		t.Fatal("invalid login was reused")
	}
}
func TestAssetCannotCarryOperatorToken(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("credential leaked into signed file request")
		}
		_, _ = w.Write([]byte("example"))
	}))
	defer srv.Close()
	c := newClient(srv.URL, "test-session")
	c.http.Transport = srv.Client().Transport
	defer c.Close()
	if raw, err := c.Asset(context.Background(), "/media/mock"); err != nil || string(raw) != "example" {
		t.Fatal(err)
	}
	for _, link := range []string{"https://not-the-desk.invalid/file", "//not-the-desk.invalid/file", "file://private/a", "/evil\\path"} {
		if _, err := c.Asset(context.Background(), link); !errors.Is(err, ErrAccess) {
			t.Fatalf("unsafe asset request %s: %v", link, err)
		}
	}
	if err := c.Upload(context.Background(), "/api/message", nil, "bad\nfile", []byte("1"), nil); err == nil || strings.Contains(err.Error(), "bad") {
		t.Fatal("bad multipart filename not rejected safely")
	}
}
