package main

import (
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"io"
	"os"
	"path/filepath"
	"qianxun/deskclient/internal/api"
	"qianxun/deskclient/internal/support"
	"reflect"
	"strconv"
	"strings"
)

func (d *desk) selectFilter(name string) {
	d.closeDialog()
	d.clearSelected()
	d.section.Set("desk")
	d.filter.Set(name)
	d.page = 1
	d.list.Set(nil)
	d.reloadList()
}
func (d *desk) reloadList() {
	if !d.c.Has("conversation.view") {
		d.list.Set(&support.Page[support.Conversation]{})
		return
	}
	d.listSeq++
	seq := d.listSeq
	filter, q, page := d.filter.Peek(), d.search.Peek(), d.page
	go func() {
		l, err := support.List(d.c, filter, q, page)
		d.post(func() {
			if seq != d.listSeq {
				return
			}
			if err != nil {
				if d.list.Peek() == nil {
					d.list.Set(&support.Page[support.Conversation]{})
				}
				d.tell(err.Error())
				return
			}
			if !reflect.DeepEqual(d.list.Peek(), &l) {
				d.list.Set(&l)
			}
			d.updateTray()
		})
	}()
}
func (d *desk) loadLibrary() {
	go func() {
		var agents []support.Operator
		var replies []support.QuickReply
		var tags []support.Tag
		ctx := d.c.Context()
		if d.c.Has("agent.view") {
			_ = d.c.Do(ctx, "GET", "/api/dashboard/agent/list_all", nil, &agents)
		}
		if d.c.Has("quickReply.view") {
			_ = d.c.Do(ctx, "GET", "/api/dashboard/quick-reply/list_all", nil, &replies)
		}
		if d.c.Has("tag.view") {
			_ = d.c.Do(ctx, "GET", "/api/dashboard/tag/list_all", nil, &tags)
		}
		d.post(func() {
			d.staff = agents
			d.replies = replies
			d.tags = support.Labels(tags)
			d.libraryRev.Set(d.libraryRev.Peek() + 1)
		})
	}()
}
func (d *desk) clearSelected() {
	d.threadSeq++
	d.active.Set(0)
	d.detail.Set(support.Conversation{})
	d.customer.Set(support.Customer{})
	d.messages.Set(nil)
	d.ready.Set(false)
	d.loading.Set(false)
}
func (d *desk) open(id int64) {
	if id <= 0 || !d.activeClient() || !d.c.Has("conversation.view") {
		return
	}
	d.closeDialog()
	d.section.Set("desk")
	if d.active.Peek() != id {
		d.clearSelected()
		if d.drafts[id] == nil {
			d.drafts[id] = ui.NewSignal("")
		}
		d.active.Set(id)
	}
	d.reloadThread(id, false)
}

func (d *desk) reloadThread(id int64, older bool) {
	if id == 0 || d.active.Peek() != id {
		return
	}
	cursor := ""
	if older {
		if h := d.messages.Peek(); h != nil && h.HasMore {
			cursor = h.Cursor
		} else {
			return
		}
	}
	d.threadSeq++
	seq := d.threadSeq
	d.loading.Set(true)
	customerID := d.customer.Peek().ID
	refreshCustomer := d.section.Peek() == "info"
	go func() {
		item, err := support.Detail(d.c, id)
		var h support.History
		if err == nil {
			h, err = support.Messages(d.c, id, cursor)
		}
		d.post(func() {
			if d.threadSeq != seq || d.active.Peek() != id {
				return
			}
			d.loading.Set(false)
			if err != nil {
				if !errors.Is(err, api.ErrOffline) {
					delete(d.drafts, id)
					if v := d.retry.Peek(); v != nil && v.ConversationID == id {
						d.retry.Set(nil)
					}
					d.closeDialog()
					d.clearSelected()
					d.section.Set("desk")
					d.tell("无法继续查看会话，已为您刷新。" + err.Error())
					d.reloadList()
					return
				}
				d.tell(err.Error())
				return
			}
			if d.customer.Peek().ID != item.CustomerID {
				d.customer.Set(support.Customer{})
			}
			if prev := d.messages.Peek(); prev != nil {
				if older {
					h.Results = support.MergeMessages(h.Results, prev.Results)
				} else {
					if len(h.Results) > 0 && len(prev.Results) > 0 && prev.Results[0].ID < h.Results[0].ID {
						h.Results = support.MergeMessages(prev.Results, h.Results)
						h.Cursor = prev.Cursor
						h.HasMore = prev.HasMore
					}
				}
			}
			d.detail.Set(item)
			d.ready.Set(true)
			if !reflect.DeepEqual(d.messages.Peek(), &h) {
				d.messages.Set(&h)
			}
			if d.focused && !d.locked && d.section.Peek() == "desk" && d.dialog.Peek() == "" && item.CurrentAssigneeID == d.c.UserID() && item.AgentUnreadCount > 0 && len(h.Results) > 0 {
				last := h.Results[len(h.Results)-1].ID
				dismiss(id)
				go func() {
					if err := support.Action(d.c, id, "read", map[string]any{"messageId": last}); err == nil {
						d.post(d.reloadList)
					}
				}()
			}
		})
		if err == nil && (refreshCustomer || customerID != item.CustomerID) && d.c.Has("customer.view") && item.CustomerID > 0 {
			var customer support.Customer
			e := d.c.Do(d.c.Context(), "GET", fmt.Sprintf("/api/dashboard/customer/%d", item.CustomerID), nil, &customer)
			d.post(func() {
				if d.active.Peek() != id || d.detail.Peek().CustomerID != item.CustomerID || d.threadSeq != seq {
					return
				}
				if e == nil && customer.ID == item.CustomerID {
					d.customer.Set(customer)
				} else {
					d.customer.Set(support.Customer{})
					if d.section.Peek() == "info" {
						d.tell("客户资料暂时不可用，请稍后重试")
					}
				}
			})
		}
	}()
}
func (d *desk) act(action string, data map[string]any) {
	if d.mutating.Peek() {
		return
	}
	id := d.active.Peek()
	if id == 0 {
		return
	}
	d.mutating.Set(true)
	go func() {
		err := support.Action(d.c, id, action, data)
		d.post(func() {
			d.mutating.Set(false)
			if err != nil {
				d.tell(err.Error())
				d.reloadThread(id, false)
				return
			}
			if d.active.Peek() == id {
				d.closeDialog()
				switch action {
				case "transfer", "close":
					delete(d.drafts, id)
					if v := d.retry.Peek(); v != nil && v.ConversationID == id {
						d.retry.Set(nil)
					}
					dismiss(id)
					d.clearSelected()
					d.section.Set("desk")
				case "assign":
					d.filter.Set("active")
					d.page = 1
					d.section.Set("desk")
					d.reloadThread(id, false)
				default:
					d.reloadThread(id, false)
				}
			}
			d.tell("操作已完成")
			d.reloadList()
			d.pulse()
		})
	}()
}

func (d *desk) send(m support.Outgoing) {
	if d.mutating.Peek() || m.ConversationID != d.active.Peek() || !d.detail.Peek().CanSend(d.c) {
		return
	}
	if ongoing := d.retry.Peek(); ongoing != nil && ongoing.ClientMsgID != m.ClientMsgID {
		d.tell("请先处理上次发送失败的消息")
		return
	}
	d.mutating.Set(true)
	d.closeDialog()
	go func() {
		result, err := support.Send(d.c, m)
		d.post(func() {
			d.mutating.Set(false)
			if err != nil {
				d.retry.Set(&result)
				d.tell("发送未确认，已保留草稿。" + err.Error())
				d.reloadThread(m.ConversationID, false)
				return
			}
			d.retry.Set(nil)
			if draft := d.drafts[m.ConversationID]; draft != nil && m.Kind == "text" && strings.TrimSpace(draft.Peek()) == m.Content {
				draft.Set("")
			}
			d.reloadThread(m.ConversationID, false)
			d.reloadList()
			d.pulse()
			dismiss(m.ConversationID)
		})
	}()
}
func (d *desk) pickFile(id int64, picture bool) {
	opts := mygo.OpenDialogOptions{Parent: d.window, Title: "选择附件"}
	if picture {
		opts.Title = "选择图片"
		opts.Filters = []mygo.FileFilter{{Name: "图片", Extensions: []string{"jpg", "jpeg", "png", "gif", "webp"}, MIMETypes: []string{"image/*"}}}
	}
	go func() {
		paths, err := mygo.Dialog.Open(opts)
		if err != nil {
			d.post(func() { d.tell("设备未允许访问文件") })
			return
		}
		if len(paths) == 0 {
			return
		}
		f, err := os.Open(paths[0])
		if err != nil {
			d.post(func() { d.tell("文件不可读，请重新选择") })
			return
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, (20<<20)+1))
		d.post(func() {
			if err != nil {
				d.tell("读取文件失败")
				return
			}
			d.confirmFile(id, filepath.Base(paths[0]), data, picture)
		})
	}()
}
func (d *desk) confirmFile(id int64, name string, data []byte, picture bool) {
	if d.active.Peek() != id || !d.detail.Peek().CanSend(d.c) {
		return
	}
	if len(data) == 0 || len(data) > 20<<20 {
		d.tell("文件为空或超过 20 MB")
		return
	}
	m := support.Draft(id, "")
	m.Kind = "attachment"
	m.Filename = name
	m.File = data
	if picture {
		m.Kind = "image"
	}
	d.chosen = &m
	d.dialog.Set("file")
}
func (d *desk) createTicket(id int64, subject, desc string) {
	if strings.TrimSpace(subject) == "" {
		d.tell("请输入工单标题")
		return
	}
	if d.mutating.Peek() {
		return
	}
	d.mutating.Set(true)
	go func() {
		err := d.c.Do(d.c.Context(), "POST", "/api/dashboard/ticket/create_from_conversation", map[string]any{"conversationId": id, "title": subject, "description": desc, "currentAssigneeId": d.c.UserID(), "tagIds": []int64{}}, nil)
		d.post(func() {
			d.mutating.Set(false)
			if err != nil {
				d.tell(err.Error())
				return
			}
			d.closeDialog()
			d.tell("已创建并关联工单")
		})
	}()
}
func (d *desk) saveAttachment(a support.Asset) {
	if !strings.HasPrefix(a.MimeType, "image/") && a.URL == "" {
		d.tell("下载链接无效，请刷新会话")
		return
	}
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "保存附件", DefaultPath: filepath.Base(a.Filename)})
		if path == "" || err != nil {
			return
		}
		b, err := d.c.Asset(d.c.Context(), a.URL)
		if err == nil {
			err = os.WriteFile(path, b, 0600)
		}
		d.post(func() {
			if err != nil {
				d.tell("保存未完成，请刷新下载链接")
			} else {
				d.tell("已保存附件")
			}
		})
	}()
}
func (d *desk) markNotification(n support.Notification) {
	go func() {
		err := d.c.Do(d.c.Context(), "POST", "/api/dashboard/notification/mark_read", map[string]int64{"id": n.ID}, nil)
		d.post(func() {
			if err != nil {
				d.tell(err.Error())
				return
			}
			if n.BizType == "conversation" && n.BizID > 0 {
				d.open(n.BizID)
				return
			}
			d.libraryRev.Set(d.libraryRev.Peek() + 1)
			d.tell("通知已读")
		})
	}()
}
func idLabel(id int64) string { return strconv.FormatInt(id, 10) }
