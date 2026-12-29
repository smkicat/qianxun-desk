package support

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"qianxun/deskclient/internal/api"
)

type fakeEndpoint func(*http.Request) (*http.Response, error)

func (f fakeEndpoint) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestAttachmentRetryReusesUploadedAssetAndClientID(t *testing.T) {
	calls := 0
	uploads := 0
	ids := []string{}
	endpoint := fakeEndpoint(func(req *http.Request) (*http.Response, error) {
		data := `{}`
		switch req.URL.Path {
		case "/api/auth/login":
			data = `{"accessToken":"stub","user":{"id":3}}`
		case "/api/dashboard/conversation/upload_attachment":
			uploads++
			if err := req.ParseMultipartForm(1024); err != nil {
				t.Fatal(err)
			}
			if req.FormValue("conversationId") != "9" {
				t.Fatal("wrong conversation")
			}
			data = `{"assetId":"file-1"}`
		case "/api/dashboard/conversation/send_message":
			calls++
			var v struct{ ClientMsgID, Payload string }
			if err := json.NewDecoder(req.Body).Decode(&v); err != nil {
				t.Fatal(err)
			}
			if v.Payload != `{"assetId":"file-1"}` {
				t.Fatal(v.Payload)
			}
			ids = append(ids, v.ClientMsgID)
			if calls == 1 {
				return nil, io.ErrUnexpectedEOF
			}
		default:
			return nil, fmt.Errorf("unexpected endpoint")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"success":true,"data":` + data + `}`))}, nil
	})
	c, _, err := (api.Gateway{Transport: endpoint}).SignIn(context.Background(), "operator", "example")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	out := Draft(9, "")
	out.Kind = "attachment"
	out.Filename = "sample.txt"
	out.File = []byte("test")
	retry, err := Send(c, out)
	if err == nil || retry.AssetID == "" {
		t.Fatal("ambiguous response lost retry state")
	}
	if _, err := Send(c, retry); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || uploads != 1 || ids[0] == "" || ids[0] != ids[1] {
		t.Fatal("retry did not preserve idempotency")
	}
}
func TestClockKeepsDateAndMinute(t *testing.T) {
	for raw, want := range map[string]string{
		"2026-12-31 23:59:55":           "2026-12-31 23:59",
		"2027-01-01 00:00:01":           "2027-01-01 00:00",
		"2026-12-24T09:15:06.123+08:00": "2026-12-24 09:15",
		"09:15":                         "09:15",
		"":                              "",
	} {
		if got := Clock(raw); got != want {
			t.Errorf("Clock(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestMessageDisplayAndHistory(t *testing.T) {
	body, a := Body(Message{MessageType: "html", Content: `<p>您好 &amp; 审核</p><img src="/api/assets/1" data-asset-id="x">`})
	if body != "您好 & 审核" || len(a) != 1 || a[0].URL != "/api/assets/1" {
		t.Fatalf("unexpected rendering %q %+v", body, a)
	}
	h := MergeMessages([]Message{{ID: 4}, {ID: 5, Content: "old"}}, []Message{{ID: 5, RecalledAt: "2026-12-01"}, {ID: 6}})
	if len(h) != 3 || h[1].RecalledAt == "" || h[1].Content != "" || h[2].ID != 6 {
		t.Fatal(h)
	}
	instant := time.Date(2026, 12, 1, 0, 1, 0, 0, time.UTC)
	if Waiting("2026-12-01 08:00:00", instant) != "等待 1 分钟" || Waiting("", instant) != "" {
		t.Fatal("wrong local timezone")
	}
}
