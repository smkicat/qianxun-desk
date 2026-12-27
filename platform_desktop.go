//go:build windows || (darwin && !ios)

package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"qianxun/deskclient/internal/admin"
)

var tray *mygo.Tray
var alerts = map[int64]*mygo.Notification{}
var quitting, hideExplained bool

func (a *application) setup() bool {
	if !mygo.App.RequestSingleInstanceLock() {
		return false
	}
	mygo.App.OnSecondInstance(func([]string, string) { a.restore() })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })
	mygo.App.OnQuitCanceled(func() { quitting = false })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if tray != nil {
			tray.Destroy()
			tray = nil
		}
		if a.login != nil {
			if d := a.login.Peek(); d != nil {
				d.resetPlatform()
				d.c.Close()
			}
		}
	})
	return true
}
func (a *application) restore() {
	if a.window == nil || a.window.IsDestroyed() {
		return
	}
	a.window.Show()
	if a.window.IsMinimized() {
		a.window.Restore()
	}
	a.window.Focus()
}
func (a *application) attach() {
	w := a.window
	startupUpdate(a)
	_ = w.SetIcon(icon)
	state := func(locked bool) { a.locked = locked; a.stateChanged() }
	mygo.Power.OnLockScreen(func() { state(true) })
	mygo.Power.OnUnlockScreen(func() { state(false) })
	mygo.Power.OnSuspend(func() { state(true) })
	mygo.Power.OnResume(func() {
		if w.IsFocused() {
			state(false)
		} else {
			a.stateChanged()
		}
	})
	w.OnFocus(func() { a.focused = true; w.FlashFrame(false); a.stateChanged() })
	w.OnBlur(func() { a.focused = false; a.stateChanged() })
	w.OnClose(func(e *mygo.CloseEvent) {
		if quitting || tray == nil {
			return
		}
		e.PreventDefault()
		if !hideExplained {
			hideExplained = true
			_, _ = mygo.Dialog.Message(mygo.MessageOptions{Parent: w, Title: "千寻客服", Message: "关闭窗口后，客服会继续在系统托盘运行。", Detail: "点击托盘或菜单栏图标，可恢复工作台或完全退出。", Buttons: []string{"知道了"}})
		}
		w.Hide()
	})
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "打开工作台", Click: func(*mygo.MenuItem, *mygo.Window) { a.restore() }},
		{Label: "查看待接入", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.restore()
			if d := a.login.Peek(); d != nil {
				d.selectFilter("pending")
			}
		}},
		{Label: "切换静音", Click: func(*mygo.MenuItem, *mygo.Window) {
			if d := a.login.Peek(); d != nil {
				d.prefs.Silent = !d.prefs.Silent
				d.savePreferences()
			}
		}},
		mygo.Separator(),
		{Label: "退出客服", Click: func(*mygo.MenuItem, *mygo.Window) {
			r, _ := mygo.Dialog.Message(mygo.MessageOptions{Title: "退出千寻客服", Message: "退出后本机将停止接收提醒，账号班次保持不变。", Detail: "如需停止派单，请先在工作台下班。", Buttons: []string{"继续值班", "退出客户端"}})
			if r.Button == 1 {
				if d := a.login.Peek(); d != nil {
					device := d.device()
					go func() { d.disconnect(device); d.post(mygo.App.Quit) }()
				} else {
					mygo.App.Quit()
				}
			}
		}},
	})
	tray, _ = mygo.NewTray(mygo.TrayOptions{ID: "com.qianxunjuhe.desk", ToolTip: "千寻客服", Icon: icon, Menu: menu})
	if tray != nil {
		tray.OnClick(a.restore)
	}
}
func (d *desk) updateTray() {
	if tray == nil {
		return
	}
	label := "千寻客服 · " + d.dutyText()
	if !d.online.Peek() {
		label += " · 连接中"
	}
	if d.prefs.Silent {
		label += " · 静音"
	}
	if !d.prefs.Enabled {
		label += " · 提醒关闭"
	}
	n := 0
	if l := d.list.Peek(); l != nil {
		for _, c := range l.Results {
			n += c.AgentUnreadCount
		}
	}
	label += fmt.Sprintf(" · 未读 %d · 待回复 %d", n, d.duty.Peek().Unreplied)
	tray.SetToolTip(label)
}
func (d *desk) resetPlatform() {
	if tray != nil {
		tray.SetToolTip("千寻客服")
	}
	for id := range alerts {
		dismiss(id)
	}
	d.window.FlashFrame(false)
}
func dismiss(id int64) {
	if n := alerts[id]; n != nil {
		n.Close()
		delete(alerts, id)
	}
}
func (d *desk) notify(message string, id int64, kind string) {
	dismiss(id)
	n := mygo.NewNotification(mygo.NotificationOptions{Title: "千寻客服", Body: message, Silent: true})
	alerts[id] = n
	n.OnClick(func() {
		if d.activeClient() {
			d.restore()
			d.open(id)
		}
	})
	if err := n.Show(); err != nil {
		d.tell("请在 系统设置中允许通知")
	}
	if !d.focused {
		d.window.FlashFrame(true)
	}
	if !d.prefs.Silent && time.Since(lastSound) > 1200*time.Millisecond {
		d.play(kind)
	}
	time.AfterFunc(30*time.Second, func() {
		d.post(func() {
			if alerts[id] == n {
				dismiss(id)
			}
		})
	})
}
func deviceStatus(bool)       {}
func (d *desk) toggleDevice() { d.prefs.Enabled = !d.prefs.Enabled; d.savePreferences(); d.pulse() }
func (d *desk) platformSettings() {
	small("检查客户端更新").OnClick(func() { go checkUpdate(d.application, true) })
	if d.window != nil {
		auto := ui.NewSignal(mygo.App.OpenAtLogin())
		ui.Checkbox(auto, "开机自动启动")
		ui.Watch(auto.Get, func(next, old bool) {
			if err := mygo.App.SetOpenAtLogin(next); err != nil {
				d.tell("开机启动设置未保存")
			}
		})
	}
	voice := ui.NewSignal(d.prefs.Voice)
	ui.Checkbox(voice, "使用中文语音提醒")
	ui.Watch(voice.Get, func(next, old bool) { d.prefs.Voice = next; d.savePreferences() })
	ui.Row().Style(full, s.Align(s.Center), s.Gap(12)).Children(func() {
		small("降低音量").OnClick(func() { d.prefs.Volume = max(0, d.prefs.Volume-10); d.savePreferences() })
		ui.Text(func() string { d.prefsRev.Get(); return fmt.Sprintf("%d%%", d.prefs.Volume) })
		small("提高音量").OnClick(func() { d.prefs.Volume = min(100, d.prefs.Volume+10); d.savePreferences() })
	})
	caption("锁屏时停止本机提醒。窗口收起到托盘后仍可接待。")
}
func (d *desk) adminView() {
	admin.New(d.c, d.open, func() { d.section.Set("desk") }).View()
}
func (d *desk) adminButton() {
	if admin.Visible(d.c) {
		small("管理后台").OnClick(func() { d.section.Set("admin") })
	}
}
func (d *desk) mobileToggle() {}
func (d *desk) pasteButton(id int64) {
	small("粘贴截图").OnClick(func() {
		b := mygo.Clipboard.ReadImage()
		if len(b) == 0 {
			d.tell("剪贴板中没有图片")
			return
		}
		d.confirmFile(id, "截图.png", b, true)
	})
}
func (d *desk) bindBack()        {}
func (d *desk) syncDuty(on bool) {}
