package main

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"qianxun/deskclient/internal/api"
	"qianxun/deskclient/internal/support"
)

const (
	sendEnter = "enter"
	sendCtrl  = "ctrl-enter"
	sendTap   = "button"
)

func preferredSendKey(value string, phone bool) string {
	if phone {
		if value == sendEnter {
			return sendEnter
		}
		return sendTap
	}
	if value == sendCtrl {
		return sendCtrl
	}
	return sendEnter
}

func (d *desk) sendOptions() {
	choices := []string{sendEnter, sendCtrl}
	if mobile {
		choices = []string{sendTap, sendEnter}
	}
	for _, mode := range choices {
		label := "Enter 发送"
		switch mode {
		case sendCtrl:
			label = "Ctrl + Enter 发送"
		case sendTap:
			label = "点击发送"
		case sendEnter:
			if mobile {
				label = "回车发送"
			}
		}
		active := func() bool { d.prefsRev.Get(); return d.prefs.SendKey == mode }
		small(label).Style(flex, s.Width(0), s.Height(40), s.TextColor(func() s.Color {
			if active() {
				return blue
			}
			return muted
		}), s.Background(func() s.Color {
			if active() {
				return soft
			}
			return surface
		})).OnClick(func() {
			if d.prefs.SendKey == mode {
				return
			}
			d.prefs.SendKey = mode
			d.savePreferences()
		})
	}
}

func (d *desk) settings() {
	d.pageBar("接待与设置")
	ui.ScrollView().Style(full, flex, s.Align(s.Center), s.Padding(14), s.Gap(12)).Children(func() {
		ui.Column().Style(full, card, s.MaxWidth(620)).Children(func() {
			ui.Text("账号值班").Style(title)
			ui.Row().Style(full, s.Align(s.Center)).Children(func() {
				ui.Text(d.dutyText).Style(s.TextColor(blue), s.FontWeight(s.Bold))
				ui.Spacer()
				d.dutyButton()
			})
			caption(func() string {
				if !d.pulseReady.Get() {
					return "正在确认服务状态。若长时间无响应，请检查网络或联系主管。"
				}
				p := d.duty.Get()
				label := map[string]string{"fixed": "固定时段", "schedule": "客服组排班", "manual": "手动上下班"}[p.Mode]
				return fmt.Sprintf("%s  ·  处理中 %d  ·  待回复 %d  ·  待接入 %d", label, p.Active, p.Unreplied, p.Waiting)
			})
		})
		ui.Column().Style(full, card, s.MaxWidth(620)).Children(func() {
			ui.Text("消息发送方式").Style(title)
			ui.Row().Style(full, s.Gap(6)).Children(d.sendOptions)
			caption(func() string {
				d.prefsRev.Get()
				if mobile {
					if d.prefs.SendKey == sendTap {
						return "回车换行，点击发送按钮回复。"
					}
					return "回车键发送。部分输入法只支持换行，可随时点击发送。"
				}
				if d.prefs.SendKey == sendCtrl {
					return "Enter 换行，Ctrl + Enter 发送。仅对本机当前账号生效。"
				}
				return "Shift + Enter 换行，Enter 发送。仅对本机当前账号生效。"
			})
		})
		ui.Column().Style(full, card, s.MaxWidth(620)).Children(func() {
			ui.Row().Style(full, s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("本机提醒").Style(title)
				ui.Spacer()
				small(func() string {
					d.prefsRev.Get()
					if d.prefs.Enabled {
						return "停止本机提醒"
					}
					return "开启本机提醒"
				}).Disabled(d.mutating).OnClick(d.toggleDevice)
			})
			silent := ui.NewSignal(d.prefs.Silent)
			ui.Checkbox(silent, "静音，只显示通知")
			ui.Watch(silent.Get, func(v, old bool) { d.prefs.Silent = v; d.savePreferences() })
			d.platformSettings()
			small("试听提醒").OnClick(d.preview)
			if runtime.GOOS != "ios" {
				caption("电脑优先提醒，锁屏、离线或超时后由手机补充提醒。通知不展示客户消息正文。")
			}
		})
		u := d.c.User()
		name, email := ui.NewSignal(u.Nickname), ui.NewSignal(u.Email)
		ui.Column().Style(full, card, s.MaxWidth(620)).Children(func() {
			ui.Text("个人资料").Style(title)
			caption("账号  " + u.Username)
			field("昵称", name, "对外显示名称")
			field("邮箱", email, "联系邮箱")
			primary("保存资料").Disabled(d.mutating).OnClick(func() {
				if strings.TrimSpace(name.Peek()) == "" {
					d.tell("请输入昵称")
					return
				}
				avatar := u.AvatarAssetID
				if avatar == "" {
					avatar = u.Avatar
				}
				data := map[string]string{"nickname": strings.TrimSpace(name.Peek()), "email": strings.TrimSpace(email.Peek()), "avatar": avatar}
				d.mutating.Set(true)
				go func() {
					err := d.c.Do(d.c.Context(), "POST", "/api/auth/profile/update", data, nil)
					if err == nil {
						err = d.c.ReloadProfile(d.c.Context())
					}
					d.post(func() {
						d.mutating.Set(false)
						if err != nil {
							d.tell(err.Error())
							return
						}
						d.tell("已保存个人资料")
					})
				}()
			})
			small("修改密码").OnClick(func() { d.dialog.Set("password") })
			small("退出登录").Style(s.TextColor(warn)).OnClick(func() { d.dialog.Set("logout") })
			caption("千寻客服  " + version)
		})
	})
}

func (d *desk) passwordForm() {
	old, next, verify := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	for _, v := range []struct {
		name  string
		value *ui.Signal[string]
	}{{"当前密码", old}, {"新密码", next}, {"确认新密码", verify}} {
		caption(v.name)
		ui.TextInput(v.value).Password(true).Label(v.name).Style(full, s.Height(40))
	}
	caption("新密码至少 15 个字符，修改后请重新登录。")
	primary("验证身份并修改").Disabled(d.mutating).OnClick(func() {
		current, p := old.Peek(), next.Peek()
		if current == "" || len([]rune(p)) < 15 || p != verify.Peek() || p == current {
			d.tell("请检查当前密码、长度和两次新密码是否一致")
			return
		}
		d.mutating.Set(true)
		go func() {
			ctx, cancel := context.WithTimeout(d.c.Context(), 25*time.Second)
			defer cancel()
			fresh, _, err := api.SignIn(ctx, d.c.User().Username, current)
			if err == nil {
				if fresh.UserID() != d.c.UserID() {
					err = api.ErrAccess
				} else {
					err = fresh.Do(ctx, "POST", "/api/dashboard/user/change_password", map[string]string{"password": p}, nil)
				}
				_ = fresh.Logout(ctx)
			}
			d.post(func() {
				d.mutating.Set(false)
				if err != nil {
					d.tell(err.Error())
					return
				}
				old.Set("")
				next.Set("")
				verify.Set("")
				d.leave(false)
				d.errorText.Set("密码已更新，请重新登录")
			})
		}()
	})
}

func (d *desk) notifications() {
	d.pageBar("通知中心")
	page := ui.NewSignal(1)
	notes := ui.NewSignal[*support.Page[support.Notification]](nil)
	seq := 0
	load := func() {
		seq++
		cur := seq
		index := page.Peek()
		go func() {
			var list support.Page[support.Notification]
			err := d.c.Do(d.c.Context(), "GET", fmt.Sprintf("/api/dashboard/notification/list?page=%d&limit=30", index), nil, &list)
			d.post(func() {
				if seq != cur || d.section.Peek() != "notifications" {
					return
				}
				if err != nil {
					d.tell(err.Error())
					return
				}
				notes.Set(&list)
			})
		}()
	}
	load()
	ui.Watch(d.libraryRev.Get, func(x, y int) { load() })
	ui.Row().Style(full, s.Padding(8), s.Align(s.Center)).Children(func() {
		small("刷新").OnClick(load)
		if d.c.Has("notification.update") {
			small("全部已读").OnClick(func() {
				go func() {
					err := d.c.Do(d.c.Context(), "POST", "/api/dashboard/notification/mark_all_read", nil, nil)
					d.post(func() {
						if err != nil {
							d.tell(err.Error())
							return
						}
						load()
					})
				}()
			})
		}
		ui.Spacer()
		small("上一页").Disabled(func() bool { return page.Get() <= 1 }).OnClick(func() { page.Set(page.Peek() - 1); load() })
		small("下一页").Disabled(func() bool { n := notes.Get(); return n == nil || page.Get()*30 >= n.Page.Total }).OnClick(func() { page.Set(page.Peek() + 1); load() })
	})
	ui.ScrollView().Style(full, flex, s.Padding(12), s.Gap(9)).Children(func() {
		ui.DynamicOn(notes.Get, func(p *support.Page[support.Notification]) {
			if p == nil {
				caption("正在加载通知…")
				return
			}
			if len(p.Results) == 0 {
				caption("暂无通知")
			}
			for _, n := range p.Results {
				ui.Column().Style(full, card).Children(func() {
					prefix := ""
					if n.ReadAt == "" {
						prefix = "未读 · "
					}
					ui.Text(prefix + n.Title).Style(title)
					caption(n.CreatedAt)
					ui.Text(n.Content).Style(s.FontSize(14))
					if d.c.Has("notification.update") {
						small("查看并标记已读").OnClick(func() { d.markNotification(n) })
					}
				})
			}
		})
	})
}
