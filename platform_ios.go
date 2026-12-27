package main

import (
	"github.com/egoist/mygo"
	"time"
)

func (a *application) setup() bool { return true }
func (a *application) attach() {
	mygo.App.OnDidBecomeActive(func() { a.focused = true; a.stateChanged() })
	mygo.App.OnDidResignActive(func() { a.focused = false; a.stateChanged() })
}
func (d *desk) notify(title string, id int64, kind string) {
	if !d.focused {
		return
	}
	d.tell(title)
	if !d.prefs.Silent && time.Since(lastSound) > 1200*time.Millisecond {
		d.play(kind)
	}
}
func (d *desk) toggleDevice() { d.prefs.Enabled = !d.prefs.Enabled; d.savePreferences(); d.pulse() }
func (d *desk) mobileToggle() {
	small(func() string {
		d.prefsRev.Get()
		if d.prefs.Enabled {
			return "停止前台提醒"
		}
		return "开启前台提醒"
	}).OnClick(d.toggleDevice)
}
func (d *desk) platformSettings() {
	caption("当前仅支持前台提醒。锁屏或切换应用后，请使用电脑接待。")
}
func (d *desk) resetPlatform()    {}
func (d *desk) syncDuty(bool)     {}
func (d *desk) updateTray()       {}
func (d *desk) adminButton()      {}
func (d *desk) adminView()        { d.workspace() }
func (d *desk) bindBack()         {}
func (d *desk) pasteButton(int64) {}
func deviceStatus(bool)           {}
func dismiss(int64)               {}
