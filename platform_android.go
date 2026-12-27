package main

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"qianxun/deskclient/internal/dutyandroid"
)

func (a *application) setup() bool { return true }

func (a *application) attach() {
	dutyandroid.Register(func(id int64) {
		if a.login == nil {
			return
		}
		if d := a.login.Peek(); d != nil && d.prefs.Enabled {
			d.open(id)
		}
	}, func() {
		if a.login == nil {
			return
		}
		if d := a.login.Peek(); d != nil && d.prefs.Enabled {
			d.prefs.Enabled = false
			d.savePreferences()
			d.pulse()
			d.tell("本机后台提醒已停止，账号班次保持不变")
		}
	})
	mygo.App.OnDidBecomeActive(func() { a.focused = true; a.stateChanged() })
	mygo.App.OnDidResignActive(func() { a.focused = false; a.stateChanged() })
}

func (d *desk) bindBack() {
	ui.Shortcut(0, ui.KeyBack, func() {
		if !d.back() {
			dutyandroid.Minimize()
		}
	})
}

func loadToken(ctx context.Context) (string, error) { return dutyandroid.Load(ctx) }
func saveToken(ctx context.Context, v string) error { return dutyandroid.Save(ctx, v) }
func clearToken(ctx context.Context) error          { return dutyandroid.Clear(ctx) }

func (d *desk) resetPlatform() {
	// leave() waits for clearToken before the next login. The plugin stops the
	// native service before clearing secrets; don't queue a second, late stop.
	d.prefs.Enabled = false
}

func (d *desk) syncDuty(on bool) {
	if on || d.mobileStopping || !d.prefs.Enabled {
		return
	}
	d.mobileStopping = true
	d.prefs.Enabled = false
	d.savePreferences()
	go func() {
		ctx, cancel := context.WithTimeout(d.c.Context(), 5*time.Second)
		defer cancel()
		err := dutyandroid.Stop(ctx)
		d.post(func() {
			d.mobileStopping = false
			d.pulse()
			if err != nil {
				d.tell("本机提醒停止失败，请在通知栏停止手机值班")
				return
			}
			d.tell("账号已下班，手机后台提醒已停止")
		})
	}()
}

func (d *desk) toggleDevice() {
	if d.mutating.Peek() || d.mobileStopping {
		return
	}
	on := !d.prefs.Enabled
	if on && (!d.pulseReady.Peek() || !d.duty.Peek().OnDuty) {
		d.tell("请先确认账号已上班，再开启手机值班")
		return
	}
	d.mutating.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(d.c.Context(), 40*time.Second)
		defer cancel()
		var err error
		if on {
			err = dutyandroid.Start(ctx)
		} else {
			err = dutyandroid.Stop(ctx)
		}
		d.post(func() {
			d.mutating.Set(false)
			if err != nil {
				if on {
					d.tell("请允许通知并在前台重新开启手机值班")
				} else {
					d.tell("未能停止手机值班，请在通知栏重试")
				}
				return
			}
			d.prefs.Enabled = on
			d.savePreferences()
			if on && !d.duty.Peek().OnDuty {
				d.syncDuty(false)
				return
			}
			d.pulse()
			deviceStatus(d.online.Peek())
			if on {
				d.tell("手机值班已开启，锁屏提醒可能受系统省电影响")
			} else {
				d.tell("手机后台提醒已停止，其他设备继续接待")
			}
		})
	}()
}
func (d *desk) platformSettings() {
	caption("手机值班期间会显示常驻通知，停止本机提醒不会让账号下班。")
	ui.Row().Style(full, s.Gap(6)).Children(func() {
		small("系统通知设置").Style(flex).OnClick(dutyandroid.Settings)
		small("后台与电池设置").Style(flex).OnClick(dutyandroid.BatterySettings)
	})
	caption("锁屏后提醒延迟时，请检查后台运行、电池限制与勿扰模式。")
	checking := ui.NewSignal(false)
	status := ui.NewSignal("")
	small("检查客户端更新").Disabled(checking).OnClick(func() {
		if checking.Peek() {
			return
		}
		checking.Set(true)
		status.Set("正在检查更新…")
		go d.checkAndroidUpdate(checking, status)
	})
	ui.Show(func() bool { return status.Get() != "" }, func() { ui.Text(status) })
}

func (d *desk) checkAndroidUpdate(checking *ui.Signal[bool], status *ui.Signal[string]) {
	defer d.post(func() { checking.Set(false) })
	ctx, cancel := context.WithTimeout(d.c.Context(), 20*time.Second)
	upgrade, err := dutyandroid.CheckUpdate(ctx, version)
	cancel()
	if err != nil {
		d.post(func() { status.Set(err.Error()) })
		return
	}
	if upgrade == nil {
		d.post(func() { status.Set("当前已是最新版本") })
		return
	}
	if d.c.Context().Err() != nil || !dutyandroid.IsForeground() {
		d.post(func() { status.Set("新版本 " + upgrade.Version() + "，请回到应用后更新") })
		return
	}
	answer, e := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: d.window, Title: "更新千寻客服",
		Message: fmt.Sprintf("下载安卓版本 %s（%.1f MB）？", upgrade.Version(), upgrade.Megabytes()),
		Detail:  "校验完成后由系统确认安装。安装将中断本机值班，请先处理手头会话。", Buttons: []string{"暂不更新", "下载并安装"},
	})
	if e != nil || answer.Button != 1 || d.c.Context().Err() != nil {
		d.post(func() { status.Set("已取消安装") })
		return
	}
	d.post(func() { status.Set("正在下载并校验签名…") })
	ctx, cancel = context.WithTimeout(d.c.Context(), 150*time.Second)
	defer cancel()
	err = upgrade.Install(ctx)
	d.post(func() {
		if err != nil {
			status.Set(err.Error())
			return
		}
		status.Set("安装包已验证，请在系统界面确认安装")
	})
}
func (d *desk) updateTray() {}
func deviceStatus(v bool)   { go dutyandroid.Update(v) }
func (d *desk) notify(title string, id int64, kind string) {
	if dutyandroid.IsForeground() {
		d.tell(title)
	}
	go dutyandroid.Notify(kind, id, !d.prefs.Silent)
}
func dismiss(id int64)              { go dutyandroid.Dismiss(id) }
func (d *desk) preview()            { dutyandroid.Test() }
func (d *desk) adminView()          { d.workspace() }
func (d *desk) adminButton()        {}
func (d *desk) pasteButton(_ int64) {}
func (d *desk) mobileToggle() {
	ui.DynamicOn(d.prefsRev.Get, func(_ int) {
		text := "开启手机值班"
		if d.prefs.Enabled {
			text = "停止手机值班"
		}
		small(text).OnClick(d.toggleDevice).Disabled(d.mutating)
	})
}
