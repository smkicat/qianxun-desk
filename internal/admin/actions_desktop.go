//go:build windows || (darwin && !ios)

package admin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var webFields = fields(heading, f("subtitle", "副标题"), f("themeColor", "主题色", "", "#2563eb"), f("position", "位置", "left=左侧|right=右侧", "right"), f("width", "窗口宽度", "", "380px"))

func (p *Panel) action(label, perm string, click func()) {
	if p.can(perm) {
		button(label, click).Disabled(p.busy)
	}
}
func (p *Panel) topActions() {
	d := p.d
	if len(d.form) > 0 && d.path != "reception/policy" && p.can(d.allowed("create")) {
		primary("新建", func() { p.editResource(true) }).Disabled(p.busy)
	}
	switch d.path {
	case "ticket":
		p.action("工单统计", "ticket.view", func() { p.inspect("工单统计", "ticket/summary") })
		p.action("保存视图", "ticket.view", func() {
			p.edit("保存视图", "ticket/save_view", "ticket.view", fields(name), nil, row{"filters": maps.Clone(p.filters)})
		})
		p.action("我的视图", "ticket.view", func() { p.goTo("ticket/view", row{}) })
	case "agent":
		p.action("客服组", "agentTeam.view", func() { p.goTo("agent-team", row{}) })
	case "agent-team-schedule":
		p.action("批量排班", "agentTeamSchedule.batchGenerate", p.batchSchedule)
		p.action("本周班表", "agentTeamSchedule.view", func() {
			now := time.Now()
			monday := now.AddDate(0, 0, -(int(now.Weekday())+6)%7)
			p.inspect("本周班表", "agent-team-schedule/calendar?startAt="+monday.Format("2006-01-02")+"T00:00&endAt="+monday.AddDate(0, 0, 7).Format("2006-01-02")+"T00:00")
		})
	case "permission":
		if p.c.Has("permission.sync") && p.c.IsAdmin() {
			p.action("同步权限", "permission.sync", func() { p.confirm("同步权限", "permission/sync", "permission.sync", row{}) })
		}
	case "reception/policy":
		if len(p.list) > 0 {
			p.action("调整策略", "admin", func() {
				item := p.list[0]
				p.edit("调整接待策略", "reception/update", "admin", p.d.form, item, row{"version": item["version"]})
			})
		}
	case "reception/report":
		if len(p.list) > 0 {
			if p.can("admin") {
				primary("导出报表", p.exportReport).Disabled(p.busy)
			}
		}
	case "knowledge-faq":
		p.action("下载模板", "knowledgeFAQ.view", func() { p.download("knowledge-faq/import_template", "问答导入模板.xlsx") })
		p.action("导入", "knowledgeFAQ.create", p.importFAQ)
		p.action("导出", "knowledgeFAQ.view", func() {
			p.download("knowledge-faq/export"+qid("knowledgeBaseId", number(p.scope["knowledgeBaseId"])), "常见问题.xlsx")
		})
	case "mcp":
		p.action("工具目录", "mcp.view", func() { p.inspect("工具目录", "mcp/catalog") })
	case "agent-run":
		p.action("运行统计", "aiAgent.view", func() { p.inspect("运行统计", "agent-run/metrics") })
		p.action("评测", "aiAgent.view", func() {
			p.diagnostic("运行评测", "agent-run/evaluate", "aiAgent.view", fields(agent, f("cases", "评测用例", "!array", "[]")), nil)
		})
	case "ai-workflow":
		p.action("从模板新建", "aiAgent.create", p.workflowTemplates)
	case "channel":
		p.action("企微客服账号", "channel.view", func() { p.inspect("企微客服账号", "channel/wxwork/kf/accounts") })
	}
}
func (p *Panel) detailView() {
	d, r := p.d, p.detail
	id := number(r["id"])
	bar(func() {
		p.businessActions()
		if p.d.path == "skill-definition" && number(r["status"]) == 2 {
			return
		}
		if len(d.form) > 0 {
			p.action("编辑", d.allowed("update"), func() { p.editResource(false) })
		}
		if d.status && !(d.path == "user" && id == p.c.UserID()) {
			next := 1
			label := "停用"
			if number(r["status"]) != 0 {
				next = 0
				label = "启用"
			}
			p.action(label, d.allowed("update"), func() {
				p.confirm(label+d.label, d.path+"/update_status", d.allowed("update"), row{"id": id, "status": next})
			})
		}
		if d.sort && len(p.list) > 1 {
			p.action("排序", d.allowed("update"), func() {
				ids := make([]int64, 0, len(p.list))
				for _, item := range p.list {
					ids = append(ids, number(item["id"]))
				}
				fixed := row{}
				if d.path == "knowledge-directory" {
					maps.Copy(fixed, p.scope)
					fixed["parentId"] = r["parentId"]
					ids = ids[:0]
					for _, item := range p.list {
						if number(item["parentId"]) == number(r["parentId"]) {
							ids = append(ids, number(item["id"]))
						}
					}
				}
				p.edit("调整顺序", d.path+"/update_sort", d.allowed("update"), fields(f("ids", "按新顺序排列本页编号", "!ids")), row{"ids": strings.Trim(str(ids), "[]")}, fixed)
			})
		}
		if d.del && !(d.path == "user" && id == p.c.UserID()) {
			p.action("删除", d.allowed("delete"), func() { p.confirm("删除"+d.label, d.path+"/delete", d.allowed("delete"), row{"id": id}) })
		}
	})
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Gap(10)).Children(func() { p.record(r) })
}
func (p *Panel) businessActions() {
	r := p.detail
	id := number(r["id"])
	ident := row{"id": id}
	switch p.d.path {
	case "conversation":
		p.conversationActions(r)
	case "ticket":
		key := row{"ticketId": id}
		p.action("写进度", "ticket.progress", func() {
			p.edit("添加进度", "ticket/progress/create", "ticket.progress", fields(f("content", "处理进度", "!memo")), nil, key)
		})
		p.action("变更状态", "ticket.changeStatus", func() {
			p.edit("变更状态", "ticket/change_status", "ticket.changeStatus", fields(f("status", "工单状态", ticketState, "pending")), r, key)
		})
		p.action("分配", "ticket.assign", func() {
			p.edit("分配工单", "ticket/assign", "ticket.assign", fields(f("toUserId", "负责人", "!id"), f("reason", "原因")), nil, key)
		})
		p.action("关联客户", "ticket.update", func() {
			p.edit("关联客户", "ticket/link_customer", "ticket.update", fields(f("customerId", "客户", "!id")), r, key)
		})
		if cid := number(r["conversationId"]); cid > 0 {
			p.action("打开会话", "conversation.view", func() { p.open(cid) })
		}
	case "ticket/view":
		p.action("应用视图", "ticket.view", func() {
			filter := object(r["filters"])
			p.goTo("ticket", nil)
			maps.Copy(p.filters, filter)
			for k, v := range filter {
				if sig := p.inputs[k]; sig != nil {
					sig.Set(str(v))
				}
			}
			p.reload()
		})
		p.action("删除视图", "ticket.view", func() { p.confirm("删除视图", "ticket/delete_view", "ticket.view", ident) })
	case "customer":
		p.action("联系方式", "customer.view", func() { p.goTo("customer-contact", row{"customerId": id}) })
		p.action("相关工单", "ticket.view", func() { p.goTo("ticket", row{"customerId": id}) })
	case "company":
		p.action("公司客户", "customer.view", func() { p.goTo("customer", row{"companyId": id}) })
	case "agent-team":
		p.action("排班", "agentTeamSchedule.view", func() { p.goTo("agent-team-schedule", row{"teamId": id}) })
		p.action("客服成员", "agent.view", func() { p.goTo("agent", row{"teamId": id}) })
	case "user":
		if id != p.c.UserID() {
			p.action("分配角色", "user.assignRole", func() {
				p.edit("分配角色", "user/assign_role", "user.assignRole", fields(f("roleIds", "角色", "ids")), row{"roleIds": r["roles"]}, row{"userId": id})
			})
			p.action("重置密码", "user.update", func() { p.confirm("重置密码", "user/reset_password", "user.update", row{"userId": id}) })
			p.action("下线所有设备", "session.revoke", func() {
				p.confirm("撤销全部登录会话", "session/revoke/by/user", "session.revoke", row{"userId": id})
			})
		}
	case "role":
		if r["canEditPermissions"] == true && p.c.Has("permission.view") {
			p.action("配置权限", "role.assignPermission", func() { p.rolePermissions(r) })
		}
	case "channel":
		p.action("回退发布比例", "channel.update", func() { p.confirm("回退发布比例", "channel/rollback_ai_agent_rollout", "channel.update", ident) })
		if str(r["channelType"]) == "web" || str(r["channelType"]) == "wechat_mp" {
			p.action("轮换渠道密钥", "channel.update", func() {
				p.confirm("轮换渠道密钥并使原凭证失效", "channel/reset_user_token_secret", "channel.update", ident)
			})
		}
	case "channel/wxwork/outbox/failed":
		for _, pair := range [][2]string{{"retry", "重新发送"}, {"ignore", "忽略失败"}} {
			op, label := pair[0], pair[1]
			if op == "ignore" && r["sendStatus"] == "ignored" {
				continue
			}
			p.action(label, "wxworkOutbox.update", func() { p.confirm(label, "channel/wxwork/outbox/"+op, "wxworkOutbox.update", ident) })
		}
	case "knowledge-base":
		for _, key := range []string{"knowledge-directory", "knowledge-document", "knowledge-faq", "knowledge-retrieve-log"} {
			d := p.all[key]
			p.action(d.label, d.allowed("view"), func() { p.goTo(key, row{"knowledgeBaseId": id}) })
		}
		p.action("重建索引", "knowledgeBase.update", func() {
			p.confirm("重建知识库索引", "knowledge-base/rebuild_index", "knowledgeBase.update", ident)
		})
		for _, pair := range [][2]string{{"search", "检索调试"}, {"answer", "问答调试"}} {
			op, label := pair[0], pair[1]
			p.action(label, "knowledgeDocument.view", func() {
				p.diagnostic(label, "knowledge-retrieve/debug/"+op, "knowledgeDocument.view", fields(f("question", "问题", "!memo"), f("topK", "召回条数", "num", "6"), f("scoreThreshold", "最低得分", "float", "0.5"), f("rerankLimit", "重排条数", "num", "3"), f("answerMode", "回答模式", "1=严格|2=辅助", "1")), row{"knowledgeBaseIds": []int64{id}})
			})
		}
	case "knowledge-document", "knowledge-faq":
		key := "documentId"
		if p.d.path == "knowledge-faq" {
			key = "faqId"
		}
		perm := p.d.allowed("update")
		p.action("重建索引", perm, func() { p.confirm("重建索引", "knowledge-retrieve/build", perm, row{key: id}) })
	case "ai-agent":
		p.action("发布", "aiAgent.update", func() { p.confirm("发布智能体", "ai-agent/publish", "aiAgent.update", ident) })
		p.action("修订记录", "aiAgent.view", func() { p.inspect("修订记录", "ai-agent/"+str(id)+"/revision/list") })
		p.action("回退版本", "aiAgent.update", func() {
			p.edit("回退版本", "ai-agent/rollback", "aiAgent.update", fields(f("revisionId", "修订编号", "!id")), nil, ident)
		})
		p.action("回退比例", "aiAgent.update", func() { p.confirm("回退发布比例", "ai-agent/rollback_rollout", "aiAgent.update", ident) })
	case "ai-workflow":
		p.workflowActions(r)
	case "skill-definition":
		if number(r["status"]) == 2 {
			p.action("恢复技能", "skillDefinition.delete", func() { p.confirm("恢复技能", "skill-definition/restore", "skillDefinition.delete", ident) })
			return
		}
		p.action("试运行", "skillDefinition.view", func() {
			p.diagnostic("试运行技能", "skill-definition/debug_run", "skillDefinition.view", fields(agent, convID, f("userMessage", "输入", "!memo")), row{"skillDefinitionId": id})
		})
		p.action("继续调试", "skillDefinition.view", func() {
			p.diagnostic("继续调试", "skill-definition/debug_resume", "skillDefinition.view", fields(agent, convID, f("checkPointId", "检查点", "!"), f("userMessage", "输入", "!memo")), nil)
		})
	case "mcp":
		data := row{"serverCode": r["code"]}
		p.action("测试连接", "mcp.view", func() { p.diagnostic("测试连接", "mcp/test_connection", "mcp.view", nil, data) })
		p.action("查看工具", "mcp.view", func() { p.diagnostic("查看工具", "mcp/list_tools", "mcp.view", nil, data) })
		p.action("调用工具", "mcp.call", func() {
			p.diagnostic("调用工具", "mcp/call_tool", "mcp.call", fields(f("toolName", "工具名称", "!"), f("arguments", "输入参数", "json", "{}")), data)
		})
	case "agent-run":
		p.action("质量反馈", "aiAgent.update", func() {
			p.edit("记录质量反馈", "agent-run/quality_feedback", "aiAgent.update", fields(f("resolutionStatus", "解决情况", "unknown=待确认|resolved=已解决|unresolved=未解决", "unknown"), f("evidenceStatus", "依据", "unknown=待确认|supported=有依据|unsupported=无依据", "unknown"), f("comment", "评价", "memo")), object(r["qualityFeedback"]), row{"agentRunId": id})
		})
	}
}
func (p *Panel) conversationActions(r row) {
	id := number(r["id"])
	status := number(r["status"])
	ownerID := number(r["currentAssigneeId"])
	data := row{"conversationId": id, "expectedAssigneeId": ownerID}
	if _, ok := r["version"]; ok {
		data["version"] = r["version"]
	}
	p.action("消息记录", "conversation.view", func() { p.inspect("消息记录", "conversation/message_list"+qid("conversationId", id)+"&limit=100") })
	if status == 3 && ownerID == p.c.UserID() {
		p.action("接待", "conversation.send", func() { p.open(id) })
	}
	if status == 2 || status == 3 && (ownerID == p.c.UserID() || p.c.IsAdmin()) {
		op, key, perm, label := "assign", "assigneeId", "conversation.assign", "分配"
		if status == 3 {
			op, key, perm, label = "transfer", "toUserId", "conversation.transfer", "转接"
		}
		if ownerID != p.c.UserID() {
			p.action("由我接管", perm, func() {
				data[key] = p.c.UserID()
				data["reason"] = "工作台接管"

				p.confirm("由我接管", "conversation/"+op, perm, data)
				e := p.editor
				e.custom = func(body row) {
					p.write(e.path, e.permission, body, func(any) { p.editor = nil; p.detail = nil; p.open(id) })
				}
			})
		}
		p.action(label, perm, func() {
			p.edit(label+"会话", "conversation/"+op, perm, fields(f(key, "目标客服", "!id"), f("reason", "原因", "!memo")), nil, data)
		})
	}
	if status == 2 {
		p.action("重试分配", "conversation.assign", func() { p.confirm("重新匹配值班客服", "conversation/dispatch", "conversation.assign", data) })
	}
	if status != 4 {
		p.action("关联客户", "conversation.linkCustomer", func() {
			p.edit("关联客户", "conversation/link_customer", "conversation.linkCustomer", fields(f("customerId", "客户", "!id")), r, data)
		})
		for _, pair := range [][2]string{{"add_tag", "添加标签"}, {"remove_tag", "移除标签"}} {
			op, label := pair[0], pair[1]
			p.action(label, "conversation.tag", func() {
				p.edit(label, "conversation/"+op, "conversation.tag", fields(f("tagId", "标签", "!id")), nil, data)
			})
		}
		if p.c.IsAdmin() || ownerID == p.c.UserID() {
			p.action("结束会话", "conversation.close", func() {
				p.edit("结束会话", "conversation/close", "conversation.close", fields(f("closeReason", "结束原因", "!memo")), nil, data)
			})
		}
	}
	p.action("新建工单", "ticket.create", func() {
		p.edit("创建关联工单", "ticket/create_from_conversation", "ticket.create", fields(heading, desc, f("tagIds", "标签", "ids"), assignee), nil, data)
	})
}
func (p *Panel) diagnostic(label, path, perm string, form []field, fixed row) {
	p.edit(label, path, perm, form, nil, fixed)
	e := p.editor
	e.custom = func(body row) {
		if !e.review {
			e.review = true
			p.redraw()
			return
		}
		p.write(path, perm, body, func(v any) { e.review = false; p.show(label+"结果", v) })
	}
}
func (p *Panel) batchSchedule() {
	today := time.Now().Format("2006-01-02")
	const perm = "agentTeamSchedule.batchGenerate"
	p.edit("预览排班", "agent-team-schedule/batch_preview", perm, fields(f("teamIds", "客服组", "!ids"), f("startDate", "起始日期", "date", today), f("endDate", "截止日期", "date", today), f("weekdays", "工作日", "!weekdays", "1,2,3,4,5"), f("startTime", "上班时间", "clock", "09:00"), f("endTime", "下班时间", "clock", "18:00"), note), nil, nil)
	e := p.editor
	e.custom = func(body row) {
		e.afterPreview = nil
		p.write(e.path, perm, body, func(v any) {
			if number(object(v)["total"]) > 0 && object(v)["conflict"] == false {
				e.afterPreview = func() { p.write("agent-team-schedule/batch_generate", perm, body, nil) }
			} else {
				p.alert("没有可生成的班次或存在冲突，请返回调整")
			}
			p.show("排班预览", v)
		})
	}
}
func (p *Panel) rolePermissions(r row) {
	p.execute(false, func(ctx context.Context) (any, error) {
		selected := map[string]bool{}
		if codes, ok := r["permissions"].([]any); ok {
			for _, code := range codes {
				selected[str(code)] = true
			}
		}
		var ids []any
		for page := 1; ; page++ {
			var result struct {
				Results []struct {
					Code string
					ID   int64
				}
				Page struct{ Total int }
			}
			err := p.c.Do(ctx, "GET", fmt.Sprintf("%spermission/list?page=%d&limit=100", root, page), nil, &result)
			if err != nil {
				return nil, err
			}
			for _, item := range result.Results {
				if selected[item.Code] {
					ids = append(ids, item.ID)
					delete(selected, item.Code)
				}
			}
			if len(result.Results) == 0 || page*100 >= result.Page.Total {
				break
			}
		}
		if len(selected) > 0 {
			return nil, errors.New("部分已有权限无法读取，已停止修改以保留原有授权")
		}
		return ids, nil
	}, func(ids any) {
		p.edit("配置权限", "role/assign_permission", "role.assignPermission", fields(f("permissionIds", "权限", "ids")), row{"permissionIds": ids}, row{"roleId": r["id"]})
	})
}
func (p *Panel) batchBar() {
	var selected []int64
	for id, ok := range p.selected {
		if ok {
			selected = append(selected, id)
		}
	}
	slices.Sort(selected)
	bar(func() {
		ui.Text(fmt.Sprintf("已选 %d 条", len(selected))).Style(muted)
		button("全选本页", func() {
			for _, r := range p.list {
				p.selected[number(r["id"])] = true
			}
			p.redraw()
		})
		button("取消选择", func() { p.selected = map[int64]bool{}; p.redraw() })
		if len(selected) == 0 {
			return
		}
		p.action("移动至目录", p.d.allowed("update"), func() {
			p.edit("批量移动", p.d.path+"/batch_move", p.d.allowed("update"), fields(directory), nil, row{"ids": selected, "knowledgeBaseId": p.scope["knowledgeBaseId"]})
		})
		p.action("批量删除", p.d.allowed("delete"), func() {
			p.confirm("批量删除 "+str(len(selected))+" 条", p.d.path+"/batch_delete", p.d.allowed("delete"), row{"ids": selected})
		})
	})
}
