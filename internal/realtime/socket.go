// Package realtime treats socket events as invalidations. The HTTP list and
// pulse remain authoritative for ownership, unread counters and alerts.
package realtime

import (
	"context"
	"github.com/gorilla/websocket"
	"qianxun/deskclient/internal/api"
	"time"
)

type Event struct {
	Type, EventID string
	Data          struct{ ConversationID int64 }
}

func Run(client *api.Client, platform string, signal func(connected bool, event Event)) {
	ctx := client.Context()
	delay := time.Second
	for ctx.Err() == nil {
		s, err := client.OpenSocket(platform)
		if err == nil {
			delay = time.Second
			signal(true, Event{Type: "resyncRequired"})
			receive(ctx, s, signal)
		}
		if ctx.Err() != nil {
			return
		}
		signal(false, Event{})
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(30*time.Second, 2*delay)
	}
}
func receive(ctx context.Context, s *websocket.Conn, signal func(bool, Event)) {
	defer s.Close()
	stop := context.AfterFunc(ctx, func() { _ = s.Close() })
	defer stop()
	s.SetReadLimit(4 << 20)
	_ = s.SetReadDeadline(time.Now().Add(70 * time.Second))
	s.SetPingHandler(func(data string) error {
		_ = s.SetReadDeadline(time.Now().Add(70 * time.Second))
		return s.WriteControl(websocket.PongMessage, []byte(data), time.Now().Add(5*time.Second))
	})
	for ctx.Err() == nil {
		var e Event
		if err := s.ReadJSON(&e); err != nil {
			return
		}
		_ = s.SetReadDeadline(time.Now().Add(70 * time.Second))
		switch e.Type {
		case "connected", "pong", "subscribed", "unsubscribed", "":
			continue
		}
		if e.EventID != "" {
			_ = s.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := s.WriteJSON(map[string]string{"type": "ack", "eventId": e.EventID}); err != nil {
				return
			}
		}
		signal(true, e)
	}
}
