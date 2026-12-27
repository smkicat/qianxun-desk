package main

import (
	"context"
	"errors"
	"fmt"
	"qianxun/deskclient/internal/api"
	"qianxun/deskclient/internal/support"
	"runtime"
	"time"
)

func (d *desk) device() support.Device {
	// Older reception APIs use two native priority classes. The socket
	// still sends the actual OS. A suspended iPhone cannot receive live alerts.
	platform := runtime.GOOS
	enabled := d.prefs.Enabled
	switch platform {
	case "darwin":
		platform = "windows"
	case "ios":
		platform = "android"
		enabled = enabled && d.focused
	}
	return support.Device{ID: d.prefs.DeviceID, Platform: platform, Enabled: enabled, Locked: d.locked, Visible: d.focused && !d.locked}
}

// Coalesce bursts and serialize pulses so an older acknowledgement cannot
// overwrite a newer shift or device change.
func (d *desk) pulse() {
	if d.pulsePending {
		d.pulseAgain = true
		return
	}
	d.pulsePending = true
	dev := d.device()
	go func() {
		ctx, cancel := context.WithTimeout(d.c.Context(), 8*time.Second)
		defer cancel()
		response, err := support.Report(ctx, d.c, dev, false)
		d.post(func() {
			d.pulsePending = false
			if err == nil {
				d.pulseReady.Set(true)
				d.duty.Set(response)
				d.syncDuty(response.OnDuty)
				d.alerts(response)
				d.updateTray()
			} else {
				d.pulseReady.Set(false)
				if errors.Is(err, api.ErrUnsupported) {
					d.online.Set(false)
				}
			}
			if d.pulseAgain {
				d.pulseAgain = false
				d.pulse()
			}
		})
	}()
}
func (d *desk) alerts(p support.Pulse) {
	now := time.Now()
	for id, when := range d.seen {
		if now.Sub(when) > 3*time.Hour {
			delete(d.seen, id)
		}
	}
	if p.Summary {
		d.tell(fmt.Sprintf("本班有 %d 个待接入、%d 个待回复", p.Waiting, p.Unreplied))
	}
	for _, a := range p.Alerts {
		if a.ID == "" || a.ConversationID <= 0 {
			continue
		}
		if _, ok := d.seen[a.ID]; ok {
			continue
		}
		d.seen[a.ID] = now
		if !d.prefs.Enabled || d.locked {
			continue
		}
		title := "客户发来新消息"
		switch a.Kind {
		case "new":
			title = "有新的客户咨询"
		case "timeout":
			title = "有咨询等待回复"
		case "supervisor":
			title = "有咨询需要主管关注"
		}
		d.notify(title, a.ConversationID, a.Kind)
	}
}
func (a *application) stateChanged() {
	if a.login == nil {
		return
	}
	if d := a.login.Peek(); d != nil {
		d.pulse()
		if a.focused && !a.locked {
			d.reloadList()
			if id := d.active.Peek(); id > 0 {
				d.reloadThread(id, false)
			}
		}
	}
}
func (d *desk) dutyText() string {
	if !d.pulseReady.Get() {
		return "状态待同步"
	}
	p := d.duty.Get()
	if !p.OnDuty {
		return "已下班"
	}
	if p.Paused {
		return "暂停接待"
	}
	if !p.CanReceive {
		return "上班 · 手动接待"
	}
	return "上班 · 接待中"
}
func (d *desk) shift(on, keep bool) {
	if d.mutating.Peek() {
		return
	}
	d.mutating.Set(true)
	go func() {
		p, err := support.ChangeDuty(d.c, on, keep)
		d.post(func() {
			d.mutating.Set(false)
			if err != nil {
				d.tell(err.Error())
				return
			}
			d.duty.Set(p)
			d.syncDuty(p.OnDuty)
			d.dialog.Set("")
			d.tell(d.dutyText())
			d.pulse()
			d.reloadList()
		})
	}()
}
func (d *desk) activeClient() bool { return d.c.Context().Err() == nil && d.login.Peek() == d }
