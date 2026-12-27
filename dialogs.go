package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"qianxun/deskclient/internal/support"
	"strings"
)

func (d *desk) pageBar(text string) {
	ui.Row().Style(full, s.Align(s.Center), s.Gap(10), s.Padding(11, 14), s.Background(paper)).Children(func() {
		small("返回").OnClick(func() { d.back() })
		ui.Text(text).Style(title)
		ui.Spacer()
		if d.mutating.Peek() {
			ui.Spinner()
		}
	})
}
func (d *desk) dialogView(name string) {
	labels := map[string]string{"quick": "快捷回复", "tags": "会话标签", "transfer": "转接会话", "close": "结束会话", "file": "确认发送文件", "ticket": "从会话创建工单", "endShift": "下班确认", "recall": "撤回消息", "takeover": "接管会话", "image": "查看图片", "logout": "退出登录", "password": "修改密码"}
	d.pageBar(labels[name])
	if name == "image" {
		if b := d.image.Peek(); b != nil {
			ui.Image(b).Fit(ui.Contain).Style(full, flex, s.Height(s.Fill))
		}
		return
	}
	id := d.active.Peek()
	ui.ScrollView().Style(full, flex, s.Align(s.Center), s.Padding(15)).Children(func() {
		ui.Column().Style(card, full, s.MaxWidth(590)).Children(func() {
			if id != 0 && name != "logout" && name != "endShift" && name != "password" {
				caption(fmt.Sprintf("#%d   %s", id, d.detail.Peek().Name()))
			}
			switch name {
			case "quick":
				search := ui.NewSignal("")
				field("查找回复", search, "标题、分组或内容")
				ui.Dynamic(func() {
					d.libraryRev.Get()
					q := strings.TrimSpace(search.Get())
					found := false
					for _, r := range d.replies {
						if !strings.Contains(r.Title+r.GroupName+r.Content, q) {
							continue
						}
						found = true
						small(ellipsis(r.Title, 26)).OnClick(func() {
							value, _ := support.Body(support.Message{MessageType: "html", Content: r.Content})
							if v := d.drafts[id]; v != nil {
								v.Set(strings.TrimSpace(v.Peek() + " " + value))
							}
							d.closeDialog()
						})
						caption(ellipsis(r.Content, 64))
					}
					if !found {
						caption("暂无匹配的快捷回复")
					}
				})
			case "tags":
				ui.Dynamic(func() {
					d.libraryRev.Get()
					if len(d.tags) == 0 {
						caption("暂无可用标签")
					}
					for _, tag := range d.tags {
						prefix, action := "添加  ", "add_tag"
						for _, item := range d.detail.Get().Tags {
							if item.ID == tag.ID {
								prefix, action = "移除  ", "remove_tag"
								break
							}
						}
						small(prefix + tag.Name).Disabled(d.mutating).OnClick(func() { d.act(action, map[string]any{"tagId": tag.ID}) })
					}
				})
			case "transfer":
				reason := ui.NewSignal("")
				target := ui.NewSignal[int64](0)
				field("转接说明", reason, "补充客户目前的处理进度")
				caption("选择接手客服")
				ui.Dynamic(func() {
					d.libraryRev.Get()
					found := false
					for _, person := range d.staff {
						if person.Status != 0 || person.ServiceStatus != 0 || person.UserID <= 0 || person.UserID == d.detail.Get().CurrentAssigneeID {
							continue
						}
						found = true
						name := person.DisplayName
						if name == "" {
							name = person.Username
						}
						small(func() string {
							if target.Get() == person.UserID {
								return "✓  " + name
							}
							return name
						}).OnClick(func() { target.Set(person.UserID) })
					}
					if !found {
						caption("暂无可转接的客服")
					}
				})
				primary("确认转接").Disabled(func() bool { return target.Get() == 0 || d.mutating.Get() }).OnClick(func() { d.act("transfer", map[string]any{"toUserId": target.Peek(), "reason": reason.Peek()}) })
			case "takeover":
				ui.Text("接管后，此会话将转给您，原客服不再负责回复。")
				primary("确认接管").Disabled(d.mutating).OnClick(func() { d.act("transfer", map[string]any{"toUserId": d.c.UserID(), "reason": "主管手动接管"}) })
			case "file":
				m := d.chosen
				if m != nil {
					ui.Text(m.Filename)
					caption(fmt.Sprintf("%.1f KB", float64(len(m.File))/1024))
					if m.Kind == "image" {
						if b, err := ui.DecodeBitmap(m.File); err == nil {
							ui.Image(b).Fit(ui.Contain).Style(full, s.Height(165))
						}
					}
					primary("发送给客户").Disabled(d.mutating).OnClick(func() { d.send(*m) })
				}
			case "ticket":
				t, b := ui.NewSignal(""), ui.NewSignal("")
				field("标题", t, "简要描述客户问题")
				caption("问题说明")
				ui.TextArea(b).Placeholder("记录处理进度与后续安排").Label("问题说明").Style(full, s.Height(138))
				primary("创建工单").Disabled(d.mutating).OnClick(func() { d.createTicket(id, t.Peek(), b.Peek()) })
			case "close":
				reason := ui.NewSignal("问题已解决")
				field("结束原因", reason, "请输入结束原因")
				primary("确认结束会话").Disabled(func() bool { return d.mutating.Get() || strings.TrimSpace(reason.Get()) == "" }).OnClick(func() { d.act("close", map[string]any{"closeReason": reason.Peek()}) })
			case "recall":
				ui.Text("撤回后，双方将只能看到撤回提示。")
				primary("确认撤回").Disabled(d.mutating).OnClick(func() { d.act("recall_message", map[string]any{"messageId": d.routePending}) })
			case "endShift":
				ui.Text(fmt.Sprintf("您有 %d 个处理中的会话。下班会同步到所有设备，系统会按后台策略处理交接。", d.duty.Get().Active))
				primary("按排班策略下班").Disabled(d.mutating).OnClick(func() { d.shift(false, false) })
				if d.duty.Get().Active > 0 && d.duty.Get().Handoff == "manual" {
					small("手动交接时保留原会话下班").Disabled(d.mutating).OnClick(func() { d.shift(false, true) })
					small("先返回处理中的会话").OnClick(func() { d.selectFilter("active") })
				}
			case "logout":
				ui.Text("退出会清除这台设备的登录和草稿，并停止本机提醒。其他设备的班次保持不变。")
				primary("退出本机账号").OnClick(func() { d.leave(false) })
			case "password":
				d.passwordForm()
			}
			small("取消").Disabled(d.mutating).OnClick(d.closeDialog)
		})
	})
}
