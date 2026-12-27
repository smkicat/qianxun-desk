package realtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestRealtimeAcknowledgementsAndCancellation(t *testing.T) {
	acknowledgements := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
		for _, frame := range []string{`{"type":"connected"}`, `{"type":"pong"}`, `{"type":"message.created","eventId":"e7","data":{"conversationId":17}}`} {
			if err = conn.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
				t.Error(err)
				return
			}
		}
		var ack map[string]string
		_, raw, err := conn.ReadMessage()
		if err != nil || json.Unmarshal(raw, &ack) != nil || ack["type"] != "ack" {
			t.Error("missing event acknowledgement", err)
			return
		}
		acknowledgements <- ack["eventId"]
		_, _, _ = conn.ReadMessage()
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ws, _, err := websocket.DefaultDialer.DialContext(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	events := make(chan Event, 4)
	go func() {
		defer close(done)
		receive(ctx, ws, func(ok bool, e Event) { events <- e })
	}()
	select {
	case got := <-acknowledgements:
		if got != "e7" {
			t.Fatal("acknowledged the wrong event")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for acknowledgement")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("logout left the socket open")
	}
	if len(events) != 1 {
		t.Fatalf("unexpected refresh count %d", len(events))
	}
	if event := <-events; event.Type != "message.created" || event.Data.ConversationID != 17 {
		t.Fatal("wrong conversation")
	}
}
