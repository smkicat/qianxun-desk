//go:build windows || (darwin && !ios)

package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type editor struct {
	label, path, permission string
	fields                  []field
	fixed                   row
	signals                 map[string]*ui.Signal[string]
	review                  bool
	afterPreview            func()
	custom                  func(row)
	flow                    *workflow
	pick                    *picker
}
type picker struct {
	key         string
	source      resource
	prompt      *ui.Signal[string]
	candidates  []row
	page, total int
	target      field
}

func (p *Panel) edit(label, path, permission string, form []field, values, fixed row) {
	if p.busy || !p.can(permission) {
		return
	}
	e := &editor{label: label, path: path, permission: permission, fields: form, fixed: fixed, signals: map[string]*ui.Signal[string]{}}
	for _, x := range form {
		value := x.initialText(values)
		if x.key == "avatar" && str(values["avatarAssetId"]) != "" {
			value = str(values["avatarAssetId"])
		}
		if x.kind == "datetime" {
			if t, err := time.Parse(time.RFC3339, value); err == nil {
				value = t.Local().Format("2006-01-02 15:04")
			}
			value = strings.Replace(value, "T", " ", 1)
			if t, err := time.Parse("2006-01-02 15:04:05", value); err == nil {
				value = t.Format("2006-01-02 15:04")
			}
		}
		e.signals[x.key] = ui.NewSignal(value)
	}
	if path == "channel/create" || path == "channel/update" {
		cfg, _ := jsonValue([]byte(e.signals["configJson"].Peek()))
		for _, x := range webFields {
			initial := x.initialText(object(cfg))
			if x.key == "title" && initial == "" {
				initial = "在线客服"
			}
			e.signals["web."+x.key] = ui.NewSignal(initial)
		}
	}
	p.editor = e
	p.alert("")
	p.redraw()
}
func (p *Panel) editResource(create bool) {
	r := maps.Clone(p.detail)
	if create {
		r = row{}
	}
	d := p.d
	verb, op := "编辑", "update"
	if create {
		verb = "新建"
		op = "create"
	}
	fixed := row{}
	if create {
		maps.Copy(fixed, p.scope)
	} else {
		fixed["id"] = r["id"]
	}
	form := slices.Clone(d.form)
	skip := func(keys ...string) {
		form = slices.DeleteFunc(form, func(x field) bool { return slices.Contains(keys, x.key) })
	}
	switch d.path {
	case "user":
		if create && !p.can("user.assignRole") {
			skip("roleIds")
		}
		if !create {
			skip("username", "roleIds")
		}
	case "role":
		if create {
			skip("sortNo")
		} else {
			skip("code")
		}
	case "ticket":
		if create {
			fixed["source"] = "manual"
		} else {
			fixed = row{"ticketId": r["id"]}
			r["tagIds"] = idList(r["tags"])
			skip("channel", "conversationId", "customerId")
		}
	case "ai-agent":
		if !create {
			r["teamIds"] = idList(r["teams"])
		}
	case "agent-team-schedule":
		if create {
			day := time.Now().Format("2006-01-02")
			r["startAt"] = day + " 09:00"
			r["endAt"] = day + " 18:00"
		}
	case "knowledge-directory", "knowledge-document", "knowledge-faq":
		if !create {
			fixed["knowledgeBaseId"] = r["knowledgeBaseId"]
		}
	case "ai-workflow":
		if create {
			p.fetch("GET", root+"ai-workflow/default-definition", nil, func(v any) { p.workflowForm(row{"definition": v}, fixed, op) })
			return
		}
		r["definition"] = r["draftDefinition"]
		p.workflowForm(r, fixed, op)
		return
	}
	p.edit(verb+d.label, d.path+"/"+op, d.allowed(op), form, r, fixed)
}
func (e *editor) body() (row, error) {
	out := row{}
	maps.Copy(out, e.fixed)
	for _, x := range e.fields {
		raw := e.signals[x.key].Peek()
		if x.kind == "datetime" {
			raw = strings.Replace(strings.TrimSpace(raw), "T", " ", 1)
			t, err := time.Parse("2006-01-02 15:04", raw)
			if err != nil {
				return nil, fmt.Errorf("%s请使用年-月-日 时:分", x.label)
			}
			raw = t.Format("2006-01-02T15:04")
		}
		v, err := x.parse(raw)
		if err != nil {
			return nil, err
		}
		out[x.key] = v
	}
	switch e.path {
	case "agent-team-schedule/create", "agent-team-schedule/update":
		if strings.Split(str(out["endAt"]), "T")[0] != strings.Split(str(out["startAt"]), "T")[0] {
			return nil, errors.New("单次排班需在同一日内完成")
		}
		if str(out["endAt"]) <= str(out["startAt"]) {
			return nil, errors.New("结束时间应晚于开始时间")
		}
	case "reception/update":
		days := str(out["weekdays"])
		for i, d := range days {
			if strings.ContainsRune(days[:i], d) {
				return nil, errors.New("工作日不能重复")
			}
		}
		if number(out["timeoutSeconds"]) > 86400 || number(out["supervisorSeconds"]) > 86400 || number(out["disconnectSeconds"]) > 86400 {
			return nil, errors.New("提醒及离线时长不可超过 86400 秒")
		}
		if len([]rune(str(out["offlineText"]))) > 500 || len([]rune(str(out["wechat"]))) > 100 {
			return nil, errors.New("离线提示最多 500 字，微信联系方式最多 100 字")
		}
		if strings.Trim(str(out["weekdays"]), "0123456") != "" {
			return nil, errors.New("工作日只能填写周日到周六对应的数字")
		}
		if len(str(out["weekdays"])) > 7 || out["start"] == out["end"] || number(out["disconnectSeconds"]) < 30 || number(out["capacity"]) > 1000 {
			return nil, errors.New("请检查工作日、起止时间、并发上限及离线暂停秒数（至少 30 秒）")
		}
		if out["version"] == nil || number(out["version"]) < 0 {
			return nil, errors.New("策略版本已失效，请重新加载")
		}
	case "channel/create", "channel/update":
		if str(out["channelType"]) == "web" {
			cfg, err := jsonValue([]byte(str(out["configJson"])))
			if err != nil {
				return nil, err
			}
			if object(cfg) == nil {
				return nil, errors.New("请检查网页渠道配置")
			}
			if e.signals["web.title"] != nil {
				for _, x := range webFields {
					v, err := x.parse(e.signals["web."+x.key].Peek())
					if err != nil {
						return nil, err
					}
					object(cfg)[x.key] = v
				}
				out["configJson"] = str(cfg)
			}
		}
	}
	return out, nil
}
func (p *Panel) write(path, perm string, body row, done func(any)) {
	if p.busy || !p.can(perm) {
		p.alert("没有执行此操作的权限")
		return
	}
	p.execute(true, func(ctx context.Context) (any, error) {
		var raw json.RawMessage
		err := p.c.Do(ctx, "POST", root+path, requestBody(path, body), &raw)
		if err != nil {
			return nil, err
		}
		return jsonValue(raw)
	}, func(v any) {
		if done != nil {
			done(v)
			return
		}
		p.reload()
		p.alert("已完成")
		if path == "user/create" || path == "user/reset_password" || path == "channel/reset_user_token_secret" {
			if val := first(object(v), "password", "userTokenSecret"); val != "" {
				p.show("请妥善保存 · 离开此页后不再显示", val)
			}
		}
	})
}
func (p *Panel) confirm(label, path, perm string, data row) {
	p.edit(label, path, perm, nil, nil, data)
	if p.editor != nil {
		p.editor.review = true
	}
}
func (p *Panel) submit() {
	e := p.editor
	if p.busy || e == nil || !p.can(e.permission) {
		return
	}
	body, err := e.body()
	if err != nil {
		p.alert(err.Error())
		return
	}
	if e.custom != nil {
		e.custom(body)
		return
	}
	if !e.review {
		e.review = true
		p.alert("")
		p.redraw()
		return
	}
	p.write(e.path, e.permission, body, nil)
}
func (p *Panel) formView() {
	e := p.editor
	if !p.can(e.permission) {
		ui.Text("权限已变更")
		return
	}
	if e.pick != nil {
		p.pickView()
		return
	}
	if e.flow != nil && !e.review {
		p.workflowView(e)
		return
	}
	bar(func() {
		button("取消", p.pop).Disabled(p.writing)
		if e.review && len(e.fields) > 0 {
			button("返回修改", func() { e.review = false; p.alert(""); p.redraw() }).Disabled(p.writing)
		}
		grow()
		label := "检查并保存"
		if e.review {
			label = "确认" + e.label
		} else if e.custom != nil {
			label = e.label
		}
		primary(label, p.submit).Disabled(p.busy)
	})
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Gap(12)).Children(func() {
		if e.review {
			caption(e.label)
			if p.detail != nil {
				fieldLine("当前记录", title(p.detail)+"  #"+str(p.detail["id"]))
			}
			if len(e.fields) == 0 {
				ui.Text("请核对操作对象，确认后将立即生效。").Style(s.TextColor(statusColor))
			}
			if body, err := e.body(); err == nil {
				p.record(body)
			} else {
				ui.Text(err.Error())
			}
			return
		}
		for _, x := range e.fields {
			if x.key == "configJson" {
				ui.DynamicOn(e.signals["channelType"].Get, func(typ string) {
					if typ == "web" {
						for _, w := range webFields {
							p.input(e, w, e.signals["web."+w.key])
						}
					} else {
						p.input(e, x, e.signals[x.key])
					}
				})
				continue
			}
			p.input(e, x, e.signals[x.key])
		}
	})
}
func (p *Panel) input(e *editor, x field, v *ui.Signal[string]) {
	label := x.label
	if x.required {
		label += " *"
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		if x.kind == "bool" {
			yes := ui.NewSignal(v.Peek() == "true")
			ui.Checkbox(yes, label)
			ui.Effect(func() { v.Set(strconv.FormatBool(yes.Get())) })
			return
		}
		ui.Row().Style(line).Children(func() {
			ui.Text(label).Style(s.FontWeight(s.Bold))
			if x.key == "avatar" && p.can("asset.create") {
				button("上传头像", func() { p.uploadAvatar(e) }).Disabled(p.busy)
			}
			if target := p.refSource(x.key); target != "" && p.can(p.all[target].allowed("view")) {
				button("选择", func() { p.startPicker(x, target) }).Disabled(p.busy)
			}
		})
		if keys, names := x.options(); len(keys) > 0 {
			ui.SelectNamed(v, keys, func(k string) string { return names[k] }).Label(label).Style(s.Width(s.Fill))
			return
		}
		switch x.kind {
		case "memo", "config", "array", "json", "lines":
			if x.kind == "lines" {
				ui.Text("每行一项").Style(muted)
			}
			h := float32(106)
			if x.kind == "json" || x.kind == "config" || x.key == "content" {
				h = 210
			}
			ui.TextArea(v).Label(label).Style(s.Width(s.Fill), s.Height(h))
		default:
			hint := map[string]string{"ids": "多个编号用逗号分隔", "id": "请输入编号", "weekdays": "1 至 7，周一至周日", "clock": "09:00", "date": "2026-12-25", "datetime": "2026-12-25 09:00", "secret": "留空保留现有密钥"}[x.kind]
			ui.TextInput(v).Password(x.kind == "secret").Placeholder(hint).Label(label).Style(s.Width(s.Fill))
		}
	})
}
func (p *Panel) refSource(k string) string {
	if k == "parentId" && p.d.path == "knowledge-directory" {
		return "knowledge-directory"
	}
	return map[string]string{"teamId": "agent-team", "teamIds": "agent-team", "userId": "user", "currentAssigneeId": "agent", "assigneeId": "agent", "toUserId": "agent", "leaderUserId": "user", "companyId": "company", "customerId": "customer", "tagId": "tag", "tagIds": "tag", "roleIds": "role", "permissionIds": "permission", "aiAgentId": "ai-agent", "aiConfigId": "ai-config", "knowledgeBaseIds": "knowledge-base", "skillIds": "skill-definition", "directoryId": "knowledge-directory", "parentId": "tag", "workflowId": "ai-workflow"}[k]
}
func (p *Panel) startPicker(x field, path string) {
	r := p.all[path]
	e := p.editor
	e.pick = &picker{source: r, page: 1, target: x, key: "id", prompt: ui.NewSignal("")}
	if r.path == "agent" {
		e.pick.key = "userId"
	}
	p.lookup()
}
func (p *Panel) lookup() {
	pk := p.editor.pick
	q := row{}
	if pk.source.path == "knowledge-directory" {
		maps.Copy(q, p.scope)
	}
	if s := strings.TrimSpace(pk.prompt.Peek()); s != "" && len(pk.source.filters) > 0 {
		q[pk.source.filters[0].key] = s
	}
	method, path, b := pk.source.listRequest(pk.page, q)
	p.fetch(method, path, b, func(v any) {
		pk.candidates, pk.total = unpack(v)
		if pk.source.path == "knowledge-directory" {
			pk.candidates = flattenTree(pk.candidates)
		}
	})
}
func (p *Panel) pickView() {
	e := p.editor
	pk := e.pick
	v := e.signals[pk.target.key]
	bar(func() {
		button("完成选择", func() { e.pick = nil; p.redraw() }).Disabled(p.busy)
		if len(pk.source.filters) > 0 {
			ui.TextInput(pk.prompt).Placeholder(pk.source.filters[0].label).Style(s.Width(150))
			button("查找", func() { pk.page = 1; p.lookup() }).Disabled(p.busy)
		}
		button("上一页", func() { pk.page--; p.lookup() }).Disabled(p.busy || pk.page < 2)
		button("下一页", func() { pk.page++; p.lookup() }).Disabled(p.busy || pk.page*perPage >= pk.total)
	})
	ui.Text(func() string { return "已选编号  " + v.Get() }).Style(muted)
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		if !p.busy && len(pk.candidates) == 0 {
			ui.Text("没有匹配的记录").Style(muted)
		}
		for _, r := range pk.candidates {
			key := str(r[pk.key])
			if number(key) <= 0 {
				continue
			}
			hint := first(r, "code", "username", "teamName", "primaryMobile")
			ui.Button(func() string {
				mark := ""
				if slices.Contains(strings.Split(strings.ReplaceAll(v.Get(), " ", ""), ","), key) {
					mark = "✓  "
				}
				return mark + title(r) + "  ·  " + hint + "  #" + key
			}).Style(s.Width(s.Fill)).Disabled(p.busy || r["assignable"] == false || r["canGrant"] == false).OnClick(func() {
				if pk.target.kind != "ids" {
					v.Set(key)
					e.pick = nil
					p.redraw()
					return
				}
				a := strings.FieldsFunc(v.Peek(), func(c rune) bool { return strings.ContainsRune(",， ", c) })
				if i := slices.Index(a, key); i >= 0 {
					a = slices.Delete(a, i, i+1)
				} else {
					a = append(a, key)
				}
				v.Set(strings.Join(a, ", "))
			})
		}
	})
}

func requestBody(path string, body row) any {
	if strings.HasSuffix(path, "/update_sort") && path != "knowledge-directory/update_sort" {
		return body["ids"]
	}
	return body
}
