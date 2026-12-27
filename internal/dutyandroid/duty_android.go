// Package dutyandroid bridges the MyGo workbench and the user-controlled
// foreground service. Server duty and this device's availability are independent.
package dutyandroid

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

var (
	native     = mygo.Native("qianxunduty")
	foreground atomic.Bool
	notices    notificationTargets
)

// Register must run once after the MyGo host starts.
func Register(onOpen func(int64), onStopped func()) {
	foreground.Store(true)
	go command("register", nil)
	mygo.App.OnDidBecomeActive(func() {
		foreground.Store(true)
		go command("resume", nil)
	})
	mygo.App.OnDidResignActive(func() { foreground.Store(false) })
	mygo.App.OnNotificationClick(func(key string) {
		if id, ok := notices.take(key); ok {
			onOpen(id)
		}
	})
	native.On("stopped", func([]byte) {
		notices.reset()
		onStopped()
	})
}

func IsForeground() bool { return foreground.Load() }

func Start(ctx context.Context) error {
	if err := native.Call(ctx, "start", nil, nil); err != nil {
		if ctx.Err() != nil {
			go command("stop", nil)
		}
		return err
	}
	return nil
}

func Stop(ctx context.Context) error {
	notices.reset()
	return native.Call(ctx, "stop", nil, nil)
}

func command(method string, args any) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = native.Call(ctx, method, args, nil)
}

func Update(connected bool) { command("update", map[string]bool{"connected": connected}) }

// The OS must not receive message text or an externally usable conversation ID.
// A stale click after sign-out or process death only opens the home screen.
func Notify(kind string, conversationID int64, sound bool) {
	if conversationID <= 0 {
		return
	}
	key := notices.add(conversationID)
	command("notify", map[string]any{"key": key, "kind": kind, "sound": sound})
}

func Dismiss(conversationID int64) {
	if key := notices.remove(conversationID); key != "" {
		command("dismiss", map[string]string{"key": key})
	}
}

func Settings()        { go command("settings", nil) }
func BatterySettings() { go command("battery", nil) }
func Test()            { go command("test", nil) }
func Minimize()        { go command("minimize", nil) }

func Load(ctx context.Context) (string, error) {
	var value string
	err := native.Call(ctx, "load", nil, &value)
	return value, err
}

func Save(ctx context.Context, token string) error {
	return native.Call(ctx, "save", map[string]string{"token": token}, nil)
}

func Clear(ctx context.Context) error {
	notices.reset()
	return native.Call(ctx, "clear", nil, nil)
}
