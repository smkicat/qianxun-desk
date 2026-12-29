package main

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"qianxun/deskclient/internal/support"
	"strings"
)

func (d *desk) thread(id int64, cols int) {
	ui.Row().Style(full, s.Background(paper), s.Padding(12), s.Gap(8), s.Align(s.Center)).Children(func() {
		if cols == 1 {
			small("返回").OnClick(func() { d.clearSelected() })
		}
		ui.Column().Style(flex, s.Gap(4)).Children(func() {
			ui.Row().Style(full, s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Button(func() string {
					c := d.detail.Get()
					if c.ID == 0 {
						return "同步会话…"
					}
					if c.QianxunMemberID != "" && c.Name() == "千寻用户 #"+c.QianxunMemberID {
						return "千寻用户  ›"
					}
					limit := 20
					if cols == 1 && c.QianxunMemberID != "" {
						limit = max(4, min(limit, (int(d.view.Size().Get().Width)-194-7*len(c.QianxunMemberID))/17))
					}
					return ellipsis(c.Name(), limit) + "  ›"
				}).Label("查看客户详情").Style(s.MinWidth(0), s.Padding(2, 0), s.BorderWidth(0), s.Background(paper), s.Justify(s.Start), s.TextColor(blue), s.FontSize(17), s.FontWeight(s.Bold), s.NoWrap(true), s.Overflow(s.Clip), s.Hover(s.Background(soft))).Disabled(func() bool { return d.detail.Get().ID != id }).OnClick(func() {
					d.section.Set("info")
					d.reloadThread(id, false)
				})
				ui.Show(func() bool { return d.detail.Get().QianxunMemberID != "" }, func() {
					ui.Text(func() string { return "ID " + d.detail.Get().QianxunMemberID }).Style(s.Background(soft), s.TextColor(blue), s.Radius(5), s.Padding(3, 6), s.FontSize(12), s.NoWrap(true))
				})
			})
			caption(func() string {
				c := d.detail.Get()
				label := "离线"
				if c.CustomerOnline {
					label = "在线"
				}
				return fmt.Sprintf("会话 #%d  ·  %s  ·  %s", id, c.State(), label)
			})
		})
		small("刷新").OnClick(func() { d.reloadThread(id, false) })
	})
	ui.ScrollView().FollowEnd().Style(full, flex, s.Gap(16), s.Padding(14)).Children(func() {
		ui.DynamicOn(d.messages.Get, func(h *support.History) {
			if h == nil {
				caption(func() string {
					if d.loading.Get() {
						return "正在同步消息…"
					}
					return "请点击刷新重试"
				})
				return
			}
			if h.HasMore {
				small("加载更早消息").Disabled(d.loading).OnClick(func() { d.reloadThread(id, true) })
			}
			if len(h.Results) == 0 {
				caption("暂无聊天记录")
			}
			for _, m := range h.Results {
				d.bubble(m, cols == 1)
			}
		})
	})
	ui.DynamicOn(func() string { c := d.detail.Get(); return fmt.Sprintf("%d/%d", c.Status, c.CurrentAssigneeID) }, func(_ string) {
		c := d.detail.Peek()
		if c.CanSend(d.c) {
			d.composer(id, cols == 1)
			return
		}
		if c.ID == 0 {
			return
		}
		ui.Row().Style(full, s.Background(paper), s.Padding(16), s.Align(s.Center)).Children(func() {
			switch {
			case c.Status == 2 && d.c.Has("conversation.assign"):
				caption("认领后可以回复")
				ui.Spacer()
				primary("认领会话").Disabled(d.mutating).OnClick(func() { d.act("assign", map[string]any{"assigneeId": d.c.UserID(), "reason": "主动接待"}) })
			case c.Status == 3 && d.c.IsAdmin() && d.c.Has("conversation.transfer"):
				caption("当前由 " + c.CurrentAssigneeName + " 接待")
				ui.Spacer()
				primary("转给我").OnClick(func() { d.dialog.Set("takeover") })
			case c.Status == 4:
				caption("会话已结束，可查阅历史记录。")
			default:
				caption("当前会话仅可查看")
			}
		})
	})
}
func (d *desk) bubble(m support.Message, narrow bool) {
	self := m.SenderType == "agent"
	shade := paper
	name := m.SenderName
	if self {
		shade = soft
		if name == "" {
			name = "客服"
		}
	} else if m.SenderType == "customer" {
		if name == "" {
			name = "客户"
		}
	} else {
		name = "系统消息"
	}
	text, assets := support.Body(m)
	ui.Row().Style(full, s.Gap(0)).Children(func() {
		if self {
			ui.Spacer()
		}
		width := float32(520)
		if narrow {
			width = max(200, min(width, d.view.Size().Get().Width-54))
		}
		align := s.Start
		if self {
			align = s.End
		}
		ui.Column().Style(s.MaxWidth(width), s.MinWidth(0), s.Gap(5), s.Align(align)).Children(func() {
			ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
				nameLimit := 14
				if narrow && self {
					nameLimit = 6
				}
				caption(ellipsis(name, nameLimit))
				if m.SentAt != "" {
					ui.Text(support.Clock(m.SentAt)).Style(subtle, s.NoWrap(true), s.Shrink(0))
				}
				if self && m.RecalledAt == "" {
					if m.CustomerRead {
						caption("已读")
					}
					if m.SenderID == d.c.UserID() && d.detail.Peek().CanSend(d.c) {
						small("撤回").Style(s.Padding(3, 7), s.FontSize(12)).OnClick(func() { d.routePending = m.ID; d.dialog.Set("recall") })
					}
				}
			})
			ui.Column().Style(s.Background(shade), s.Padding(11, 14), s.Radius(10), s.MinWidth(0), s.Gap(7)).Children(func() {
				if text != "" {
					ui.Text(text).Selectable().Style(s.FontSize(15), s.TextColor(ink))
				}
				for _, a := range assets {
					d.attachment(m.MessageType == "image" || strings.HasPrefix(a.MimeType, "image/"), a)
				}
			})
		})
		if !self {
			ui.Spacer()
		}
	})
}
func (d *desk) attachment(isImage bool, a support.Asset) {
	if a.URL == "" {
		caption(ellipsis(a.Filename, 25) + " · 请刷新会话获取附件")
		return
	}
	if isImage {
		bitmap := ui.NewSignal[*ui.Bitmap](nil)
		failed := ui.NewSignal(false)
		owner := ui.Current()
		visible := true
		ui.OnCleanup(func() { visible = false })
		go func() {
			data, err := d.c.Asset(d.c.Context(), a.URL)
			var b *ui.Bitmap
			if err == nil {
				if cfg, _, e := image.DecodeConfig(bytes.NewReader(data)); e == nil && int64(cfg.Height)*int64(cfg.Width) <= 16000000 {
					b, _ = ui.DecodeBitmap(data)
				}
			}
			owner.Post(func() {
				if !visible || !d.activeClient() {
					return
				}
				if b == nil {
					failed.Set(true)
					return
				}
				bitmap.Set(b)
			})
		}()
		ui.DynamicOn(bitmap.Get, func(b *ui.Bitmap) {
			if b != nil {
				ui.Image(b).Fit(ui.Contain).Style(s.Width(180), s.Height(146), s.Cursor(s.CursorPointer)).OnClick(func() { d.image.Set(b); d.dialog.Set("image") })
			} else {
				caption(func() string {
					if failed.Get() {
						return "无法预览此图片"
					}
					return "正在加载图片…"
				})
			}
		})
	}
	if !mobile {
		small("保存 " + ellipsis(a.Filename, 18)).OnClick(func() { d.saveAttachment(a) })
	} else if !isImage {
		caption(ellipsis(a.Filename, 22))
	}
}

func (d *desk) composer(id int64, narrow bool) {
	draft := d.drafts[id]
	post := func() {
		if d.mutating.Peek() || d.retry.Peek() != nil || d.active.Peek() != id || strings.TrimSpace(draft.Peek()) == "" {
			return
		}
		d.send(support.Draft(id, draft.Peek()))
	}
	ui.Column().Style(full, s.Padding(10, 12), s.Gap(8), s.Background(paper)).Children(func() {
		ui.DynamicOn(d.retry.Get, func(m *support.Outgoing) {
			if m == nil {
				return
			}
			ui.Row().Style(full, s.Align(s.Center)).Children(func() {
				ui.Text(fmt.Sprintf("#%d 发送未确认", m.ConversationID)).Style(flex, s.TextColor(warn))
				if m.ConversationID == id {
					small("重试").Disabled(d.mutating).OnClick(func() { d.send(*m) })
				} else {
					small("查看").OnClick(func() { d.open(m.ConversationID) })
				}
				small("取消重试").Disabled(d.mutating).OnClick(func() { d.retry.Set(nil) })
			})
		})
		ui.Row().Style(full, s.Gap(6), s.Align(s.Center), s.Overflow(s.ScrollX)).Children(func() {
			if d.c.Has("quickReply.view") {
				small("快捷回复").Style(s.TextColor(blue), s.Background(soft)).OnClick(func() { d.loadLibrary(); d.dialog.Set("quick") })
			}
			small("图片").OnClick(func() { d.pickFile(id, true) })
			if !mobile {
				small("附件").OnClick(func() { d.pickFile(id, false) })
				d.pasteButton(id)
			}
			if narrow && d.c.Has("conversation.transfer") {
				small("转接").OnClick(func() { d.loadLibrary(); d.dialog.Set("transfer") })
			}
		})
		editor := func() {
			input := ui.TextArea(draft).Placeholder("输入回复…")
			// MyGo skips OnTextKey during IME composition. Leave Shift+Enter,
			// paste, and unbound Enter to the native multiline editor.
			input.OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter {
					return false
				}
				switch d.prefs.SendKey {
				case sendEnter:
					if k.Mods != 0 {
						return false
					}
				case sendCtrl:
					if k.Mods != ui.Ctrl {
						return false
					}
				default:
					return false
				}
				post()
				return true
			}).Label("回复内容")
			if narrow {
				input.Lines(1, 4).Style(flex, s.MinHeight(42), s.MaxHeight(106), s.FontSize(15), s.Background(surface), s.Radius(10))
			} else {
				input.Lines(3, 6).Style(full, s.MinHeight(72), s.MaxHeight(138), s.FontSize(15), s.Background(surface), s.Radius(8))
			}
		}
		if !narrow {
			editor()
		}
		ui.Row().Style(full, s.Align(s.Center), s.Gap(8)).Children(func() {
			if narrow {
				editor()
			} else {
				caption(func() string {
					d.prefsRev.Get()
					if d.prefs.SendKey == sendCtrl {
						return "Enter 换行"
					}
					return "Shift + Enter 换行"
				})
				ui.Spacer()
				mode := ui.NewSignal(d.prefs.SendKey)
				ui.SelectNamed(mode, []string{sendEnter, sendCtrl}, func(v string) string {
					if v == sendCtrl {
						return "Ctrl + Enter 发送"
					}
					return "Enter 发送"
				}).Label("发送方式").Style(s.Width(168), s.Height(36), s.FontSize(13), s.BorderWidth(0), s.TextColor(muted))
				ui.Watch(mode.Get, func(next, old string) {
					d.prefs.SendKey = next
					d.savePreferences()
				})
			}
			primary("发送").Style(s.MinWidth(72), s.Height(40)).Disabled(func() bool { return d.mutating.Get() || strings.TrimSpace(draft.Get()) == "" || d.retry.Get() != nil }).OnClick(post)
		})
	})
}

func (d *desk) info(page bool) {
	if page {
		d.pageBar("客户详情")
	}
	ui.ScrollView().Style(full, flex, s.Align(s.Center), s.Background(func() s.Color {
		if page {
			return surface
		}
		return paper
	}), s.Padding(12)).Children(func() {
		group := ui.Column().Style(full, s.MaxWidth(620), s.Gap(14), s.Background(paper))
		if page {
			group.Style(card)
		}
		group.Children(func() {
			ui.Dynamic(func() {
				c := d.detail.Get()
				if c.ID <= 0 {
					caption("正在获取会话…")
					return
				}
				u := d.customer.Get()
				if !d.c.Has("customer.view") || u.ID != c.CustomerID {
					u = support.Customer{}
				}
				if !page {
					caption("客户信息")
				}
				ui.Text(c.Name()).Selectable().Style(s.FontSize(18), s.FontWeight(s.Bold))
				if c.QianxunMemberID != "" {
					if page && c.QianxunUsername != "" {
						small("复制用户名").OnClick(func() { mygo.Clipboard.WriteText(c.QianxunUsername); d.tell("已复制用户名") })
					}
					ui.Row().Style(full, s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text("千寻聚合 ID  "+c.QianxunMemberID).Selectable().Style(flex, s.TextColor(blue), s.FontSize(13))
						small("复制").Label("复制用户 ID").OnClick(func() { mygo.Clipboard.WriteText(c.QianxunMemberID); d.tell("已复制用户 ID") })
					})
				} else {
					caption("未关联平台账号")
				}
				if page {
					ui.Box().Style(full, s.Height(1), s.Background(line))
					ui.Text(fmt.Sprintf("会话 #%d  ·  %s", c.ID, c.State())).Style(s.FontWeight(s.Bold))
					if !d.c.Has("customer.view") {
						caption("当前权限仅可查看会话资料。")
					}
				}
				fields := [][2]string{{"接待客服", c.CurrentAssigneeName}, {"客服组", c.CurrentTeamName}, {"电话", u.PrimaryMobile}, {"邮箱", u.PrimaryEmail}, {"公司", u.Company.Name}, {"备注", u.Remark}}
				if page {
					if u.Name != "" && u.Name != c.Name() && u.Name != "千寻用户 #"+c.QianxunMemberID {
						fields = append(fields, [2]string{"客户名称", u.Name})
					}
					fields = append(fields, [2]string{"首次建档", u.CreatedAt}, [2]string{"最近活跃", u.LastActiveAt})
				}
				for _, kv := range fields {
					if kv[1] != "" {
						ui.Row().Style(full, s.Gap(8)).Children(func() {
							ui.Text(kv[0]).Style(subtle, s.Width(60))
							ui.Text(kv[1]).Selectable().Style(flex, s.FontSize(13))
						})
					}
				}
				if len(c.Tags) > 0 {
					for _, t := range c.Tags {
						ui.Text(t.Name).Style(s.Background(soft), s.TextColor(blue), s.Padding(4, 9), s.Radius(5))
					}
				}
				if d.c.Has("conversation.tag") {
					small("管理标签").OnClick(func() { d.loadLibrary(); d.dialog.Set("tags") })
				}
				if !mobile && d.c.Has("ticket.create") {
					small("新建关联工单").OnClick(func() { d.dialog.Set("ticket") })
				}
				if c.Status == 4 || (!d.c.Has("conversation.close") && (c.Status != 3 || !d.c.Has("conversation.transfer"))) {
					return
				}
				ui.Box().Style(full, s.Height(1), s.Background(line))
				ui.Text("会话操作").Style(s.FontSize(15), s.FontWeight(s.Bold))
				if c.Status == 3 && d.c.Has("conversation.transfer") {
					small("转接同事").OnClick(func() { d.loadLibrary(); d.dialog.Set("transfer") })
					if d.c.IsAdmin() && c.CurrentAssigneeID != d.c.UserID() {
						primary("接管会话").OnClick(func() { d.dialog.Set("takeover") })
					}
				}
				if c.Status != 4 && d.c.Has("conversation.close") {
					small("结束会话").Style(s.TextColor(warn)).OnClick(func() { d.dialog.Set("close") })
				}
			})
		})
	})
}
