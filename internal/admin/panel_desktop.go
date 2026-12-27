//go:build windows || (darwin && !ios)

// Package admin renders the desktop management workspace. Data is kept in
// memory for one signed-in client and refreshed on every navigation.
package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"qianxun/deskclient/internal/api"
)

type managementAPI interface {
	Context() context.Context
	UserID() int64
	Has(string) bool
	IsAdmin() bool
	Do(context.Context, string, string, any, any) error
	Upload(context.Context, string, map[string]string, string, []byte, any) error
	Download(context.Context, string) ([]byte, error)
}

type Panel struct {
	c                      managementAPI
	open                   func(int64)
	back                   func()
	ui                     *ui.Context
	revision               *ui.Signal[int]
	message                *ui.Signal[string]
	sidebar                *ui.Signal[bool]
	all                    map[string]resource
	d                      resource
	page, total            int
	filters, scope         row
	inputs                 map[string]*ui.Signal[string]
	list                   []row
	detail                 row
	selected               map[int64]bool
	editor                 *editor
	result                 any
	resultLabel            string
	cancel                 context.CancelFunc
	requestID              int
	busy, writing, started bool
	failed                 bool
}

// Visible reports whether this account can enter a management module.
// A desk-only agent still has the normal chat workspace.
func Visible(c *api.Client) bool {
	if c == nil || c.Context().Err() != nil {
		return false
	}
	if c.IsAdmin() {
		return true
	}
	for _, permission := range []string{"ticket.view", "customer.view", "company.view", "agent.view", "agentTeam.view", "agentTeamSchedule.view", "quickReply.view", "tag.view", "channel.view", "wxworkOutbox.view", "knowledgeBase.view", "aiConfig.view", "aiAgent.view", "skillDefinition.view", "mcp.view", "user.view", "role.view", "permission.view"} {
		if c.Has(permission) {
			return true
		}
	}
	return c.Has("conversation.assign") || c.Has("conversation.transfer")
}

func New(c *api.Client, openConversation func(id int64), back func()) *Panel {
	return &Panel{c: c, open: openConversation, back: back, all: catalog()}
}
func (p *Panel) can(code string) bool {
	if code == "admin" {
		return p.c.IsAdmin() && p.c.Has("conversation.view")
	}
	return p.c.Has(code)
}
func (p *Panel) redraw()          { p.revision.Set(p.revision.Peek() + 1) }
func (p *Panel) alert(msg string) { p.message.Set(msg) }
func (p *Panel) goTo(path string, scope row) {
	d, ok := p.all[path]
	if !ok || !p.can(d.allowed("view")) || p.writing {
		return
	}
	if path == "desk" {
		p.back()
		return
	}
	p.scope = scope
	p.d = d
	p.page = 1
	p.inputs = map[string]*ui.Signal[string]{}
	p.filters = row{}
	if path == "dashboard" {
		p.filters["range"] = "today"
	}
	if path == "reception/report" {
		p.filters["days"] = 7
		p.inputs["operator"] = ui.NewSignal("")
		p.inputs["days"] = ui.NewSignal("7")
	}
	for _, x := range d.filters {
		p.inputs[x.key] = ui.NewSignal("")
	}
	p.reload()
}
func (p *Panel) execute(write bool, fn func(context.Context) (any, error), done func(any)) {
	if p.writing || p.c.Context().Err() != nil {
		return
	}
	if p.cancel != nil {
		p.cancel()
	}
	ctx, cancel := context.WithCancel(p.c.Context())
	p.cancel = cancel
	p.requestID++
	seq := p.requestID
	p.busy = true
	p.writing = write
	p.failed = false
	p.alert("")
	p.redraw()
	go func() {
		v, err := fn(ctx)
		if ctx.Err() != nil {
			return
		}
		p.ui.Post(func() {
			if seq != p.requestID || ctx.Err() != nil {
				return
			}
			p.busy = false
			p.writing = false
			if err != nil {
				p.failed = true
				p.alert(err.Error())
			} else {
				done(v)
			}
			p.redraw()
		})
	}()
}
func (p *Panel) fetch(method, path string, body any, done func(any)) {
	p.execute(false, func(ctx context.Context) (any, error) {
		var raw json.RawMessage
		if err := p.c.Do(ctx, method, path, body, &raw); err != nil {
			return nil, err
		}
		return jsonValue(raw)
	}, done)
}
func (p *Panel) reload() {
	if p.writing {
		return
	}
	p.detail = nil
	p.editor = nil
	p.result = nil
	p.list = nil
	p.total = 0
	p.selected = map[int64]bool{}
	q := maps.Clone(p.filters)
	maps.Copy(q, p.scope)
	method, path, body := p.d.listRequest(p.page, q)
	p.fetch(method, path, body, func(v any) {
		p.list, p.total = unpack(v)
		if p.d.path == "reception/report" && p.inputs["operator"] != nil {
			key := strings.ToLower(strings.TrimSpace(p.inputs["operator"].Peek()))
			if key != "" {
				p.list = slices.DeleteFunc(p.list, func(r row) bool {
					return !strings.Contains(strings.ToLower(str(r["name"])), key) && str(r["userId"]) != key
				})
				p.total = len(p.list)
			}
		}
		if p.d.path == "reception/report" {
			slices.SortStableFunc(p.list, func(a, b row) int { return strings.Compare(str(a["name"]), str(b["name"])) })
			for _, r := range p.list {
				if str(r["name"]) == "" {
					r["name"] = "未分配"
				}
			}
		}
		if p.d.path == "knowledge-directory" {
			p.list = flattenTree(p.list)
			p.total = len(p.list)
		}
	})
}
func flattenTree(items []row) []row {
	var result []row
	for _, r := range items {
		result = append(result, r)
		result = append(result, flattenTree(rows(r["children"]))...)
	}
	return result
}
func (p *Panel) selectRow(item row) {
	if p.busy {
		return
	}
	p.alert("")
	if p.d.noDetail || number(item["id"]) < 1 {
		p.detail = item
		p.redraw()
		return
	}
	p.fetch("GET", root+p.d.path+"/"+str(item["id"]), nil, func(v any) {
		r := object(v)
		if r == nil {
			p.alert("记录已失效，请刷新列表")
			return
		}
		if x := object(r["ticket"]); x != nil {
			x["progresses"] = r["progresses"]
			r = x
		}
		p.detail = maps.Clone(item)
		maps.Copy(p.detail, r)
		// Only the list handlers compute the current operator’s grant scope.
		switch p.d.path {
		case "role":
			p.detail["canEditPermissions"] = item["canEditPermissions"]
			p.detail["assignable"] = item["assignable"]
		case "permission":
			p.detail["canGrant"] = item["canGrant"]
		}
	})
}
func (p *Panel) inspect(label, path string) {
	p.fetch("GET", root+path, nil, func(v any) { p.show(label, v) })
}
func (p *Panel) show(label string, v any) {
	p.resultLabel = label
	if v == nil {
		v = []any{}
	}
	p.result = v
	p.redraw()
}
func (p *Panel) pop() {
	if p.writing {
		return
	}
	if p.cancel != nil {
		p.cancel()
	}
	p.busy = false
	p.failed = false
	p.alert("")
	switch {
	case p.result != nil:
		p.result = nil
	case p.editor != nil && p.editor.pick != nil:
		p.editor.pick = nil
	case p.editor != nil:
		p.editor = nil
	case p.detail != nil:
		p.detail = nil
	case p.scope != nil:
		switch p.d.path {
		case "customer-contact":
			p.goTo("customer", nil)
		case "knowledge-faq", "knowledge-document", "knowledge-directory", "knowledge-retrieve-log":
			p.goTo("knowledge-base", nil)
		case "ticket/view":
			p.goTo("ticket", nil)
		case "agent-team":
			p.goTo("agent", nil)
		default:
			p.goTo(p.d.path, nil)
		}
	default:
		p.back()
	}
	p.redraw()
}
func (p *Panel) View() {
	if !p.started {
		p.ui = ui.Current()
		p.revision = ui.NewSignal(0)
		p.message = ui.NewSignal("")
		p.sidebar = ui.NewSignal(p.ui.Size().Peek().Width >= 980)
		p.started = true
		p.goTo("dashboard", nil)
	}
	ui.OnCleanup(func() {
		if p.cancel != nil {
			p.cancel()
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
		ui.Show(p.sidebar, func() { p.navigation() })
		ui.DynamicOn(p.revision.Get, func(_ int) {
			if p.c.Context().Err() != nil {
				return
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
				if !p.can(p.d.allowed("view")) {
					ui.Text("权限已变更，请重新选择菜单")
					return
				}
				p.header()
				ui.Text(p.message).Style(s.TextColor(statusColor), s.Width(s.Fill)).Hidden(func() bool { return p.message.Get() == "" })
				if p.busy {
					ui.Text("正在处理…").Style(s.TextColor(s.Palette.TextMuted))
				}
				if p.result != nil {
					p.resultView()
					return
				}
				if p.editor != nil {
					p.formView()
					return
				}
				if p.detail != nil {
					p.detailView()
					return
				}
				p.tableView()
			})
		})
	})
}

var (
	line        = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))
	surface     = s.Of(s.Width(s.Fill), s.Background(s.Palette.Surface), s.Radius(8), s.Padding(12), s.Gap(10))
	statusColor = s.LightDark(s.Hex("#98461a"), s.Hex("#ffbc74"))
	accent      = s.LightDark(s.Hex("#165ac1"), s.Hex("#89baf9"))
	soft        = s.LightDark(s.Hex("#e5efff"), s.Hex("#1f3455"))
	muted       = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
)

func button(label string, fn func()) ui.Element {
	return ui.Button(label).OnClick(fn).Style(s.NoWrap(true), s.Height(34), s.Padding(7, 12), s.Radius(7), s.FontSize(13))
}
func primary(label string, fn func()) ui.Element {
	return ui.PrimaryButton(label).OnClick(fn).Style(s.NoWrap(true), s.Height(34), s.Padding(7, 12), s.Radius(7), s.FontSize(13))
}
func bar(fn func())        { ui.Row().Style(line, s.Overflow(s.ScrollX)).Children(fn) }
func grow()                { ui.Box().Style(s.Grow(1)) }
func caption(label string) { ui.Text(label).Style(s.FontSize(15), s.FontWeight(s.Bold)) }
func (p *Panel) navigation() {
	ui.Column().Style(s.Width(180), s.Height(s.Fill), s.Background(s.Palette.Surface), s.Padding(12), s.Gap(8)).Children(func() {
		ui.Text("千寻客服").Style(s.FontSize(18), s.TextColor(accent), s.FontWeight(s.Bold), s.Padding(6, 10))
		button("返回接待工作台", p.back).Style(s.Width(s.Fill), s.Background(soft), s.TextColor(accent), s.BorderWidth(0)).Disabled(func() bool { p.revision.Get(); return p.writing || p.editor != nil })
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Gap(2)).Children(func() {
			for _, g := range groups {
				drawn := false
				for _, id := range g.ids {
					if id == "agent" && !p.can("agent.view") && p.can("agentTeam.view") {
						id = "agent-team"
					}
					d := p.all[id]
					if !p.can(d.allowed("view")) {
						continue
					}
					if !drawn {
						ui.Text(g.name).Style(muted, s.Padding(12, 10, 4, 10))
						drawn = true
					}
					b := ui.Button(d.label).Style(s.Width(s.Fill), s.Height(32), s.FontSize(14), s.Justify(s.Start), s.Padding(6, 15), s.Radius(6), s.Background(func() s.Color {
						p.revision.Get()
						if id == p.d.path {
							return soft
						}
						return s.Palette.Surface
					}), s.TextColor(func() s.Color {
						p.revision.Get()
						if id == p.d.path {
							return accent
						}
						return s.Palette.Text
					}), s.BorderWidth(0), s.Hover(s.Background(soft))).Disabled(func() bool { p.revision.Get(); return p.writing || p.editor != nil })
					b.OnClick(func() {
						if p.ui.Size().Peek().Width < 980 {
							p.sidebar.Set(false)
						}
						p.goTo(id, nil)
					})
				}
			}
		})
		button("收起导航", func() { p.sidebar.Set(false) }).Style(s.Width(s.Fill), s.BorderWidth(0), s.TextColor(s.Palette.TextMuted))
	})
}
func (p *Panel) header() {
	ui.Row().Style(line, s.MinHeight(40)).Children(func() {
		ui.Show(func() bool { return !p.sidebar.Get() }, func() { button("菜单", func() { p.sidebar.Set(true) }) })
		label := p.d.label
		if p.result != nil {
			label = p.resultLabel
		} else if p.editor != nil {
			label = p.editor.label
		} else if p.detail != nil {
			label += "  /  " + title(p.detail)
		}
		if p.detail != nil || p.scope != nil || p.editor != nil || p.result != nil {
			button("返回", p.pop).Disabled(p.writing)
		}
		ui.Text(label).Style(s.FontSize(20), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Overflow(s.Clip))
		if p.editor == nil && p.result == nil {
			ui.Row().Style(s.Gap(8), s.MaxWidth(func() float32 {
				available := p.ui.Size().Get().Width - 155
				if p.sidebar.Get() {
					available -= 180
				}
				return max(80, available)
			}), s.Overflow(s.ScrollX)).Children(func() {
				button("刷新", p.reload).Disabled(p.busy)
				if p.detail == nil {
					p.topActions()
				}
			})
		}
	})
}
func (p *Panel) tableView() {
	if p.d.path == "dashboard" {
		bar(func() {
			for _, n := range []int{1, 7, 30} {
				label := map[int]string{1: "今日", 7: "近 7 天", 30: "近 30 天"}[n]
				v := map[int]string{1: "today", 7: "7d", 30: "30d"}[n]
				button(label, func() {
					p.filters["range"] = v
					p.reload()
				}).Disabled(p.busy || str(p.filters["range"]) == v)
			}
		})
	}
	if p.d.path == "reception/report" {
		p.reportFilters()
	}
	if len(p.d.filters) > 0 {
		p.filterBar()
	}
	if len(p.list) == 0 {
		if p.busy {
			return
		}
		if p.failed {
			button("重新加载", p.reload)
			return
		}
		label := "暂无记录"
		if len(p.filters) > 0 {
			label = "没有符合条件的记录"
		}
		ui.Text(label).Style(muted, s.Padding(18))
		return
	}
	if p.d.path == "dashboard" {
		p.overview(p.list[0])
		return
	}
	if p.d.path == "reception/policy" {
		p.policy(p.list[0])
		return
	}
	batch := p.d.path == "knowledge-faq" || p.d.path == "knowledge-document"
	if batch {
		p.batchBar()
	}
	ui.Column().Style(surface, s.Grow(1), s.MinHeight(0), s.Padding(12), s.Gap(0)).Children(func() {
		if p.d.path == "reception/report" {
			ui.Row().Style(line, s.Padding(4, 6, 14, 6)).Children(func() {
				caption("客服明细")
				ui.Text(fmt.Sprintf("共 %d 人", p.total)).Style(muted)
				grow()
				ui.Text("平均首响仅统计已回复的会话").Style(muted, s.SingleLine(true), s.Overflow(s.Clip))
			})
		}
		ui.Row().Style(line, s.Padding(10, 12), s.Background(s.Palette.Background), s.Radius(6)).Children(func() {
			if batch {
				ui.Box().Style(s.Width(24))
			}
			ui.Text("编号").Style(muted, s.Width(54))
			for _, x := range p.d.columns {
				ui.Text(x.label).Style(muted, s.Width(0), s.Grow(1), s.SingleLine(true), s.Overflow(s.Clip))
			}
			ui.Text("操作").Style(muted, s.Width(56), s.TextAlign(s.Center))
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Gap(0)).Children(func() {
			for _, item := range p.list {
				id := number(item["id"])
				ui.Row().Style(line, s.Padding(8, 12), s.Background(s.Palette.Surface), s.FontSize(14), s.Hover(s.Background(soft))).Children(func() {
					if batch {
						b := "□"
						if p.selected[id] {
							b = "☑"
						}
						button(b, func() { p.selected[id] = !p.selected[id]; p.redraw() }).Style(s.Width(24)).Label("选择 " + title(item))
					}
					ui.Text(first(item, "id", "userId")).Style(muted, s.Width(54), s.SingleLine(true), s.Overflow(s.Clip))
					for _, x := range p.d.columns {
						v := display(x, item[x.key])
						if p.d.path == "conversation" && x.key == "customerName" {
							v = memberIdentity(item) + " · " + v
						}
						if p.d.path == "reception/report" && x.key == "firstReplySeconds" && v != "—" {
							v = reportDuration(number(item[x.key]))
						}
						cell := ui.Text(truncate(v, 48)).Style(s.Width(0), s.Grow(1), s.SingleLine(true), s.Cursor(s.CursorPointer), s.Overflow(s.Clip)).OnClick(func() { p.selectRow(item) })
						if p.d.path == "reception/report" && (x.key == "unreplied" || x.key == "overdue") && number(item[x.key]) > 0 {
							cell.Style(s.TextColor(statusColor), s.FontWeight(s.Bold))
						}
					}
					button("详情", func() { p.selectRow(item) }).Style(s.Width(56), s.Height(30), s.BorderWidth(0), s.TextColor(accent), s.Background(soft))
				})
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			}
		})
		if p.page == 1 && len(p.list) >= p.total {
			return
		}
		ui.Row().Style(line, s.PaddingTop(10)).Children(func() {
			ui.Text(fmt.Sprintf("共 %d 条 · 第 %d 页", p.total, p.page)).Style(muted)
			grow()
			button("上一页", func() { p.page--; p.reload() }).Disabled(p.busy || p.page == 1)
			button("下一页", func() { p.page++; p.reload() }).Disabled(p.busy || len(p.list) >= p.total || p.page*perPage >= p.total)
		})
	})
}
func (p *Panel) filterBar() {
	apply := func() {
		if p.busy {
			return
		}
		applied := row{}
		for _, x := range p.d.filters {
			if s := strings.TrimSpace(p.inputs[x.key].Peek()); s != "" {
				v, e := x.parse(s)
				if e != nil {
					p.alert(e.Error())
					return
				}
				applied[x.key] = v
			}
		}
		p.filters = applied
		p.page = 1
		p.reload()
	}
	ui.Row().Style(line, s.Padding(12), s.Background(s.Palette.Surface), s.Radius(8)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Overflow(s.ScrollX)).Children(func() {
			for _, x := range p.d.filters {
				target := p.inputs[x.key]
				if keys, names := x.options(); len(keys) > 0 {
					names[""] = "全部" + x.label
					ui.SelectNamed(target, append([]string{""}, keys...), func(k string) string { return names[k] }).Label(x.label).Style(s.Width(122))
				} else {
					ui.TextInput(target).OnSubmit(apply).Placeholder(x.label).Label(x.label).Style(s.Width(142), s.Height(34), s.FontSize(14))
				}
			}
		})
		primary("查询", apply).Disabled(p.busy)
		button("清空", func() { p.goTo(p.d.path, p.scope) }).Disabled(p.busy)
	})
}
func display(x field, v any) string {
	val := str(v)
	if val == "" {
		return "—"
	}
	if _, names := x.options(); names[val] != "" {
		return names[val]
	}
	if b, ok := v.(bool); ok {
		if b {
			return "是"
		}
		return "否"
	}
	if t, e := time.Parse(time.RFC3339, val); e == nil {
		return t.Local().Format("2006-01-02 15:04:05")
	}
	return val
}
func (p *Panel) resultView() {
	if p.editor != nil && p.editor.afterPreview != nil {
		primary("确认执行", func() { p.editor.afterPreview() }).Disabled(p.busy)
	}
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		if strings.HasPrefix(p.resultLabel, "请妥善保存") {
			secret := ui.NewSignal(str(p.result))
			show := ui.NewSignal(false)
			ui.TextInput(secret).ReadOnly(true).Password(func() bool { return !show.Get() }).Label("一次性凭证").Style(s.Width(s.Fill))
			ui.Checkbox(show, "显示本次凭证")
			return
		}
		if p.resultLabel == "消息记录" {
			p.messageResults()
			return
		}
		if p.resultLabel == "版本历史" {
			p.versionResults()
			return
		}
		if p.resultLabel == "排班预览" {
			p.scheduleResults()
			return
		}
		if a := rows(p.result); len(a) > 0 {
			for _, r := range a {
				p.record(r)
			}
		} else if r := object(p.result); r != nil {
			p.record(r)
		} else {
			ui.Text(display(field{}, p.result)).Style(s.Width(s.Fill))
		}
	})
}
func fieldLine(label, value string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Padding(4, 0)).Children(func() {
		ui.Text(label).Style(muted, s.Width(142))
		ui.Text(value).Style(s.Grow(1), s.MinWidth(0))
	})
}
func (p *Panel) record(item row) {
	keys := slices.Sorted(maps.Keys(item))
	ui.Column().Style(surface).Children(func() {
		for _, k := range keys {
			x := p.fieldFor(k)
			v := item[k]
			if sensitive(k) || v == nil || str(v) == "" {
				continue
			}
			if _, ok := v.([]any); ok || object(v) != nil {
				v = pretty(redacted(v))
			}
			fieldLine(x.label, display(x, v))
		}
	})
}
func sensitive(k string) bool {
	l := strings.ToLower(k)
	for _, s := range []string{"password", "secret", "apikey", "token", "authorization", "configjson", "cookie", "headers", "signedurl", "verificationcode"} {
		if strings.Contains(l, s) {
			return true
		}
	}
	return false
}
func redacted(v any) any {
	switch a := v.(type) {
	case row:
		m := row{}
		for k, z := range a {
			if !sensitive(k) {
				m[k] = redacted(z)
			}
		}
		return m
	case []any:
		y := make([]any, len(a))
		for i, z := range a {
			y[i] = redacted(z)
		}
		return y
	default:
		return v
	}
}
func (p *Panel) fieldFor(k string) field {
	if title := moreLabels[k]; title != "" {
		return f(k, title)
	}
	for _, set := range [][]field{p.d.columns, p.d.form, p.d.filters} {
		for _, x := range set {
			if x.key == k {
				return x
			}
		}
	}
	label := map[string]string{"id": "编号", "createdAt": "创建时间", "updatedAt": "最后更新", "createUserName": "创建人", "updateUserName": "更新人", "description": "描述", "name": "名称", "remark": "备注", "content": "内容", "status": "状态", "statusName": "状态", "channelId": "渠道编号", "customerId": "客户编号", "conversationId": "会话编号", "groupName": "分组", "teamId": "客服组", "teamName": "客服组", "userId": "用户编号", "version": "版本", "progresses": "处理进度", "roles": "角色", "permissions": "权限", "tags": "标签", "title": "标题", "message": "消息", "errorMessage": "错误信息", "items": "明细", "total": "合计", "conflict": "冲突", "durationMs": "耗时（毫秒）", "lastMessageAt": "最新消息时间", "lastMessageSummary": "最新消息", "currentAssigneeName": "负责人", "currentAssigneeId": "负责人编号", "agentUnreadCount": "客服未读", "closeReason": "结束原因", "closedAt": "结束于"}[k]
	if label == "" {
		label = k
	}
	return f(k, label)
}
func (p *Panel) overview(item row) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Gap(12)).Children(func() {
		totals := object(item["summary"])
		ui.Row().Style(line).Children(func() {
			for _, x := range []field{f("todayNewConversations", "今日咨询"), f("pendingDispatchConversations", "待接入"), f("processingConversations", "正在处理"), f("onlineAgents", "在线客服")} {
				ui.Column().Style(s.Grow(1), s.MinWidth(104), s.Background(soft), s.Padding(14), s.Radius(8)).Children(func() {
					ui.Text(x.label).Style(muted)
					ui.Text(display(x, totals[x.key])).Style(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(accent))
				})
			}
		})
		for _, r := range rows(item["alerts"]) {
			ui.Text(first(r, "title") + "  " + str(r["description"])).Style(s.TextColor(statusColor))
		}
		p.chart(item)
		caption("客服组负载")
		for _, r := range rows(object(item["agentStats"])["teamLoads"]) {
			fieldLine(str(r["teamName"]), fmt.Sprintf("在线 %s 人     接待中 %s     等待 %s     并发上限 %s", str(r["onlineAgents"]), str(r["processingConversations"]), str(r["waitingConversations"]), str(r["maxConcurrentCapacity"])))
		}
		p.distribution(item)
		caption("每日明细")
		for _, r := range rows(object(item["conversationStats"])["trend"]) {
			fieldLine(str(r["date"]), "新增 "+str(r["newCount"])+"     已结束 "+str(r["closedCount"]))
		}
	})
}
func (p *Panel) policy(item row) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Column().Style(surface).Children(func() {
			for _, x := range p.d.form {
				fieldLine(x.label, display(x, item[x.key]))
			}
		})
	})
}
func qid(key string, id int64) string {
	return "?" + url.QueryEscape(key) + "=" + strconv.FormatInt(id, 10)
}
