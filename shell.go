package main

import (
	"context"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"qianxun/deskclient/internal/support"
	"strings"
	"time"
)

var (
	logo, _ = ui.DecodeBitmap(icon)
	paper   = s.Hex("#FFFFFF")
	surface = s.Hex("#F3F6FA")
	soft    = s.Hex("#E6F0FF")
	ink     = s.Hex("#10243D")
	muted   = s.Hex("#52667A")
	line    = s.Hex("#DFE6EF")
	blue    = s.Hex("#205CD7")
	green   = s.Hex("#08725F")
	warn    = s.Hex("#AF4423")
	full    = s.Width(s.Fill)
	flex    = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0))
	title   = s.Of(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(ink))
	subtle  = s.Of(s.FontSize(13), s.TextColor(muted))
	card    = s.Of(s.Background(paper), s.Radius(12), s.Padding(18), s.BorderWidth(1), s.BorderColor(line), s.Gap(12))
)

func primary[V ui.StringValue](v V) ui.Element {
	b := ui.PrimaryButton(v).Style(s.Padding(10, 15), s.FontSize(14), s.Radius(8), s.NoWrap(true))
	if mobile {
		b.Style(s.MinHeight(44))
	}
	return b
}
func small[V ui.StringValue](v V) ui.Element {
	b := ui.Button(v).Style(s.Padding(9, 11), s.Background(surface), s.TextColor(ink), s.Hover(s.Background(soft)), s.BorderWidth(0), s.Radius(7), s.FontSize(13), s.NoWrap(true))
	if mobile {
		b.Style(s.MinHeight(42), s.Padding(8, 10), s.FontSize(14))
	}
	return b
}
func caption[V ui.StringValue](v V) { ui.Text(v).Style(subtle) }
func field(name string, v *ui.Signal[string], hint string) {
	ui.Column().Style(full, s.Gap(6)).Children(func() { caption(name); ui.TextInput(v).Label(name).Placeholder(hint).Style(full, s.Height(40)) })
}
func ellipsis(v string, n int) string {
	v = strings.Join(strings.Fields(v), " ")
	r := []rune(v)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return v
}
func (d *desk) disconnect(device support.Device) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = support.Report(ctx, d.c, device, true)
}
func (d *desk) back() bool {
	if d.dialog.Peek() != "" {
		d.closeDialog()
		return true
	}
	if d.section.Peek() != "desk" {
		d.section.Set("desk")
		return true
	}
	if d.active.Peek() > 0 {
		d.clearSelected()
		return true
	}
	return false
}
func (d *desk) closeDialog() {
	d.dialog.Set("")
	d.chosen = nil
	d.image.Set(nil)
}
func (d *desk) shell() {
	d.bindBack()
	ui.Show(func() bool { return d.notice.Get() != "" }, func() {
		ui.Row().Style(full, s.Background(soft), s.Padding(8, 14), s.Align(s.Center)).Children(func() {
			ui.Text(d.notice).Style(flex, s.TextColor(blue))
			small("收起").OnClick(func() { d.notice.Set("") })
		})
	})
	ui.Column().Style(full, flex, s.Gap(0)).Children(func() {
		ui.DynamicOn(d.dialog.Get, func(name string) {
			if name != "" {
				d.dialogView(name)
				return
			}
			ui.DynamicOn(d.section.Get, func(page string) {
				switch page {
				case "admin":
					d.adminView()
				case "settings":
					d.settings()
				case "notifications":
					d.notifications()
				case "info":
					d.info(true)
				default:
					d.workspace()
				}
			})
		})
	})
}
func (d *desk) workspace() {
	ui.DynamicOn(func() int {
		w := d.view.Size().Get().Width
		if w < 760 {
			return 1
		}
		if w < 1110 {
			return 2
		}
		return 3
	}, func(cols int) {
		tight := cols == 1
		ui.Show(func() bool { return !tight || d.active.Get() == 0 }, func() { d.header(tight); ui.Box().Style(full, s.Height(1), s.Background(line)) })
		ui.Row().Style(full, flex, s.Gap(1), s.Background(line)).Children(func() {
			ui.Show(func() bool { return !tight || d.active.Get() == 0 }, func() {
				left := ui.Column().Style(s.Width(300), s.Height(s.Fill), s.Background(paper), s.Gap(12), s.Padding(16, 12))
				if tight {
					left.Style(full)
				}
				left.Children(func() { d.sidebar(tight) })
			})
			ui.Show(func() bool { return !tight || d.active.Get() != 0 }, func() {
				ui.Column().Style(flex, s.Height(s.Fill), s.Background(surface), s.Gap(0)).Children(func() {
					ui.DynamicOn(d.active.Get, func(id int64) {
						if id == 0 {
							ui.Column().Style(full, flex, s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
								ui.Image(logo).Fit(ui.Contain).Style(s.Width(54), s.Height(54))
								ui.Text("选择会话，开始接待").Style(title)
								caption("在左侧选择一个会话，或前往待接入列表认领。")
								small("查看待接入").OnClick(func() { d.selectFilter("pending") })
							})
							return
						}
						d.thread(id, cols)
					})
				})
			})
			if cols == 3 {
				ui.Show(func() bool { return d.active.Get() > 0 }, func() {
					ui.Column().Style(s.Width(273), s.Height(s.Fill), s.Background(paper)).Children(func() { d.info(false) })
				})
			}
		})
	})
}
func (d *desk) header(tight bool) {
	ui.Column().Style(full, s.Background(paper), s.Padding(10, 14), s.Gap(8)).Children(func() {
		ui.Row().Style(full, s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Image(logo).Fit(ui.Contain).Style(s.Width(26), s.Height(26))
			ui.Text("千寻客服").Style(title)
			if !tight {
				ui.Box().Style(s.Width(1), s.Height(18), s.Background(line))
				caption(ellipsis(d.c.User().Nickname, 10))
			}
			ui.Text(func() string {
				if !d.online.Get() {
					return "正在重连"
				}
				return "已连接"
			}).Style(s.FontSize(12), s.Padding(4, 7), s.Radius(5), s.Background(surface), s.TextColor(func() s.Color {
				if d.online.Get() {
					return green
				}
				return warn
			}))
			ui.Spacer()
			if !tight {
				ui.Text(d.dutyText).Style(s.TextColor(blue), s.FontWeight(s.Bold))
				d.dutyButton()
				ui.Box().Style(s.Width(1), s.Height(20), s.Background(line))
				d.adminButton()
			}
			small("通知").OnClick(func() { d.section.Set("notifications") })
			small("设置").OnClick(func() { d.section.Set("settings") })
		})
		if tight {
			ui.Row().Style(full, s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(d.dutyText).Style(flex, s.TextColor(blue))
				d.dutyButton()
				d.mobileToggle()
				if !mobile {
					d.adminButton()
				}
			})
		}
	})
}
func (d *desk) dutyButton() {
	ui.DynamicOn(func() string {
		if !d.pulseReady.Get() {
			return "重连"
		}
		p := d.duty.Get()
		if p.Mode != "manual" {
			return "查看班次"
		}
		if p.OnDuty {
			return "下班"
		}
		return "上班"
	}, func(action string) {
		b := small(action).Disabled(d.mutating)
		if action == "上班" {
			b.Style(s.TextColor(blue), s.Background(soft))
		}
		b.OnClick(func() {
			switch action {
			case "重连":
				d.pulse()
				d.reloadList()
			case "查看班次":
				d.section.Set("settings")
			case "上班":
				d.shift(true, false)
			case "下班":
				d.dialog.Set("endShift")
			}
		})
	})
}
func (d *desk) sidebar(tight bool) {
	ui.Row().Style(full, s.Align(s.Center)).Children(func() {
		ui.Text("会话").Style(title)
		ui.Spacer()
		caption(func() string {
			if !d.pulseReady.Get() {
				return "状态同步中"
			}
			p := d.duty.Get()
			return fmt.Sprintf("待接入 %d  ·  待回复 %d", p.Waiting, p.Unreplied)
		})
	})
	query := ui.NewSignal(d.search.Peek())
	search := func() { d.search.Set(strings.TrimSpace(query.Peek())); d.page = 1; d.reloadList() }
	ui.Row().Style(full, s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.TextInput(query).Placeholder("搜索客户或消息").OnSubmit(search).Label("搜索会话").Style(flex, s.Height(38), s.Background(surface), s.BorderWidth(0), s.Radius(8))
		small("搜索").Style(s.Height(38), s.TextColor(blue), s.Background(soft)).OnClick(search)
		ui.Show(func() bool { return query.Get() != "" || d.search.Get() != "" }, func() {
			small("清空").OnClick(func() { query.Set(""); search() })
		})
	})
	ui.Row().Style(full, s.Gap(3), s.Padding(3), s.Background(surface), s.Radius(9)).Children(func() {
		for _, item := range [][2]string{{"active", "处理中"}, {"pending", "待接入"}, {"closed", "已关闭"}} {
			small(item[1]).Style(flex, s.Width(0), s.Height(35), s.TextColor(func() s.Color {
				if d.filter.Get() == item[0] {
					return blue
				}
				return muted
			}),
				s.Background(func() s.Color {
					if d.filter.Get() == item[0] {
						return paper
					}
					return surface
				})).OnClick(func() { d.selectFilter(item[0]) })
		}
	})
	ui.ScrollView().Style(flex, full, s.Gap(5)).Children(func() {
		ui.DynamicOn(d.list.Get, func(p *support.Page[support.Conversation]) {
			if p == nil {
				caption("正在同步会话…")
				return
			}
			if len(p.Results) == 0 {
				text := "暂无会话"
				if d.search.Peek() != "" {
					text = "未找到匹配的会话"
				}
				ui.Column().Style(full, s.Gap(12), s.Padding(24, 8), s.Align(s.Center)).Children(func() {
					caption(text)
					small("刷新").OnClick(d.reloadList)
				})
				return
			}
			for _, c := range p.Results {
				ui.Column().Style(full, s.Padding(12), s.Radius(9), s.Gap(7), s.Cursor(s.CursorPointer),
					s.Background(func() s.Color {
						if d.active.Get() == c.ID {
							return soft
						}
						return paper
					}), s.Hover(s.Background(surface))).OnClick(func() { d.open(c.ID) }).Children(func() {
					ui.Row().Style(full, s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(ellipsis(c.Name(), 13)).Style(flex, s.FontWeight(s.Bold), s.FontSize(15), s.SingleLine(true), s.Overflow(s.Clip))
						ui.Text(support.Clock(c.LastMessageAt)).Style(subtle, s.NoWrap(true), s.Shrink(0))
						if c.AgentUnreadCount > 0 {
							ui.Text(fmt.Sprint(c.AgentUnreadCount)).Style(s.FontSize(12), s.TextColor(paper), s.Background(blue), s.Padding(2, 6), s.Radius(9))
						}
					})
					ui.Text(ellipsis(c.LastMessageSummary, 40)).Style(full, subtle, s.SingleLine(true), s.Overflow(s.Clip))
					ui.Row().Style(full, s.Align(s.Center)).Children(func() {
						if c.QianxunMemberID != "" {
							caption("ID " + c.QianxunMemberID + "  ·  " + c.State())
						} else {
							caption(fmt.Sprintf("#%d  ·  %s", c.ID, c.State()))
						}
						ui.Spacer()
						ui.Text(func() string { return support.Waiting(c.UnrepliedSince, d.clock.Get()) }).Style(s.FontSize(12), s.TextColor(warn))
					})
				})
			}
		})
	})
	ui.DynamicOn(d.list.Get, func(p *support.Page[support.Conversation]) {
		if d.page <= 1 && (p == nil || p.Page.Total <= 50) {
			return
		}
		ui.Row().Style(full, s.Align(s.Center), s.Gap(8)).Children(func() {
			small("上一页").Disabled(d.page <= 1).OnClick(func() { d.page--; d.reloadList() })
			ui.Spacer()
			caption(fmt.Sprintf("第 %d 页", d.page))
			ui.Spacer()
			small("下一页").Disabled(p == nil || d.page*50 >= p.Page.Total).OnClick(func() { d.page++; d.reloadList() })
		})
	})
}
