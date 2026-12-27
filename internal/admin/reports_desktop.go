//go:build windows || (darwin && !ios)

package admin

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var moreLabels = map[string]string{
	"qianxunMemberId": "已验证平台用户 ID", "username": "登录名", "nickname": "昵称", "customerName": "客户", "userType": "用户类型",
	"assignedAt": "分配时间", "lastActiveAt": "最近活动", "currentTeamId": "客服组编号", "priority": "优先级", "senderType": "发送方",
	"lastMessageId": "最后消息编号", "customerUnreadCount": "客户未读", "customerLastReadMessageId": "客户已读至", "customerLastReadAt": "客户最近阅读", "agentLastReadMessageId": "客服已读至", "agentLastReadAt": "客服最近阅读",
	"closedBy": "结束人编号", "closedByName": "结束人", "participants": "会话参与者", "contactValue": "联系方式", "contactType": "联系方式类型", "isPrimary": "主要联系方式", "verifiedAt": "验证时间",
	"createdBy": "创建人编号", "createdByName": "创建人", "handledAt": "处理时间", "customer": "客户资料", "source": "来源", "channel": "渠道",
	"roleIds": "角色编号", "permissionIds": "权限编号", "canGrant": "允许授予", "canEditPermissions": "允许配置权限", "assignable": "允许分配", "isSystem": "系统内置", "apiPath": "接口路径", "type": "类型",
	"lastLoginIp": "上次登录 IP", "avatarAssetId": "头像素材编号", "leaderUsername": "组长账号", "lastOnlineAt": "最近在线", "lastStatusAt": "最近状态更新",
	"ids": "选中编号", "aiConfigName": "模型名称", "publishedVersionId": "发布版本编号", "draftDefinition": "草稿定义", "definition": "流程定义", "error": "错误", "errors": "校验信息", "valid": "校验通过",
	"workflowId": "工作流编号", "aiAgentId": "接待智能体编号", "assigneeId": "分配给", "toUserId": "转给", "expectedAssigneeId": "原负责人", "reason": "操作原因",
	"ticketId": "工单编号", "ticketNo": "工单号", "teamIds": "客服组编号", "roleId": "角色编号", "tagId": "标签编号", "tagIds": "标签编号", "documentId": "文档编号", "faqId": "问答编号",
	"agentRevisionId": "修订编号", "workflowVersionId": "工作流版本编号", "workflowVersion": "工作流版本", "workflowRunId": "工作流运行编号", "startedAt": "开始时间", "endedAt": "结束时间",
	"publishedAt": "发布时间", "publishedByName": "发布人", "publishedById": "发布人编号", "indexError": "索引错误", "indexedAt": "建立索引时间", "contentHash": "内容摘要", "indexStatus": "索引状态",
	"serviceModeName": "接待模式", "handoffModeName": "转人工方式", "fallbackModeName": "兜底方式", "previousRolloutPercent": "上次发布比例", "previousAiAgentRolloutPercent": "上次发布比例",
	"nextRetryAt": "下次重试", "sendStatus": "发送状态", "mode": "模式", "start": "开始", "end": "结束", "wechat": "微信联系方式", "offlineText": "离线文案",
	"filters": "筛选条件", "progresses": "处理进度", "all": "全部", "pending": "待处理", "inProgress": "处理中", "done": "已处理", "unassigned": "未分配", "mine": "我的", "stale": "超期",
	"contact": "联系人", "company": "公司", "result": "结果", "steps": "步骤", "nodes": "节点", "toolCalls": "工具调用", "traceData": "追踪信息", "qualityFeedback": "质量反馈", "payload": "内容数据", "annotation": "注释",
	"userId": "用户编号", "parentId": "上级编号", "directoryPath": "目录路径", "knowledgeBaseId": "知识库编号", "knowledgeBaseName": "知识库名称", "inputPreview": "输入预览", "outputPreview": "输出预览", "sourceMessageId": "消息编号", "revisionId": "修订编号",
}

func memberIdentity(r row) string {
	if uid := strings.TrimSpace(str(r["qianxunMemberId"])); uid != "" {
		return "平台 #" + uid
	}
	return "访客"
}
func reportDuration(seconds int64) string {
	if seconds < 60 {
		return fmt.Sprintf("%d 秒", seconds)
	}
	if seconds < 3600 {
		return fmt.Sprintf("%d 分 %02d 秒", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}

func (p *Panel) reportFilters() {
	op, days := p.inputs["operator"], p.inputs["days"]
	n := number(p.filters["days"])
	custom := ui.NewSignal(n != 1 && n != 7 && n != 30)
	apply := func() {
		if p.busy {
			return
		}
		n := number(days.Peek())
		if n < 1 || n > 366 {
			p.alert("统计天数范围为 1 至 366 天")
			return
		}
		p.filters["days"] = n
		p.reload()
	}
	ui.Column().Style(surface, s.Padding(12, 14), s.Gap(10)).Children(func() {
		ui.DynamicOn(func() bool {
			width := p.ui.Size().Get().Width
			if p.sidebar.Get() {
				width -= 180
			}
			return width >= 940
		}, func(wide bool) {
			period := func() {
				ui.Row().Style(s.Gap(3), s.Padding(3), s.Background(s.Palette.Background), s.Radius(8)).Children(func() {
					for _, n := range []int{1, 7, 30} {
						label := fmt.Sprintf("近 %d 天", n)
						if n == 1 {
							label = "近 24 小时"
						}
						b := button(label, func() { days.Set(fmt.Sprint(n)); apply() }).Disabled(p.busy).Style(s.Height(30), s.Padding(6, 10), s.BorderWidth(0), s.Background(s.Palette.Background))
						if number(p.filters["days"]) == int64(n) {
							b.Style(s.Background(s.Palette.Surface), s.TextColor(accent), s.FontWeight(s.Bold))
						}
					}
					button("自定义", func() { custom.Set(!custom.Peek()); days.Set(str(p.filters["days"])) }).Style(s.Height(30), s.Padding(6, 10), s.BorderWidth(0), s.Background(s.Palette.Background), s.TextColor(func() s.Color {
						if custom.Get() {
							return accent
						}
						return s.Palette.Text
					}))
				})
				ui.Show(custom, func() {
					ui.Text("近").Style(muted)
					ui.TextInput(days).OnSubmit(apply).Label("天数").Style(s.MinWidth(0), s.Width(60), s.Height(34), s.FontSize(14))
					ui.Text("天").Style(muted)
				})
			}
			search := func() {
				ui.TextInput(op).OnSubmit(apply).Placeholder("客服姓名或账号编号").Label("筛选客服").Style(s.Width(200), s.Height(34), s.FontSize(14))
				primary("筛选", apply).Disabled(p.busy)
				button("重置", func() { p.goTo("reception/report", nil) }).Disabled(p.busy)
			}
			if wide {
				ui.Row().Style(line).Children(func() { period(); grow(); search() })
			} else {
				bar(period)
				bar(search)
			}
		})
	})
	if len(p.list) == 0 {
		return
	}
	var received, waiting, overdue int64
	for _, r := range p.list {
		received += number(r["received"])
		waiting += number(r["unreplied"])
		overdue += number(r["overdue"])
	}
	ui.Row().Style(line, s.Gap(12)).Children(func() {
		for _, metric := range []struct {
			label string
			count int64
			color s.Color
		}{
			{"接待总量", received, accent},
			{"待回复", waiting, s.Hex("#A55F08")},
			{"当前超时", overdue, s.Hex("#B33D42")},
		} {
			ui.Column().Style(s.Width(0), s.MinWidth(0), s.Grow(1), s.Background(s.Palette.Surface), s.Radius(10), s.Padding(16), s.Gap(10)).Children(func() {
				ui.Row().Style(line).Children(func() {
					ui.Box().Style(s.Width(4), s.Height(14), s.Radius(2), s.Background(metric.color))
					ui.Text(metric.label).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Overflow(s.Clip))
				})
				ui.Text(fmt.Sprintf("%d 次", metric.count)).Style(s.FontSize(23), s.FontWeight(s.Bold), s.SingleLine(true), s.Overflow(s.Clip))
			})
		}
	})
}
func (p *Panel) chart(item row) {
	trend := rows(object(item["conversationStats"])["trend"])
	if len(trend) == 0 {
		return
	}
	completed := s.LightDark(s.Hex("#16846a"), s.Hex("#4cd5b4"))
	peak := int64(1)
	var opened, closed int64
	for _, r := range trend {
		newCount, done := number(r["newCount"]), number(r["closedCount"])
		peak = max(peak, newCount, done)
		opened += newCount
		closed += done
	}
	ui.Column().Style(surface).Children(func() {
		ui.Row().Style(line).Children(func() {
			caption("咨询趋势")
			grow()
			ui.Text(fmt.Sprintf("新增 %d", opened)).Style(s.TextColor(accent))
			ui.Text(fmt.Sprintf("已结束 %d", closed)).Style(s.TextColor(completed))
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(126)).Draw(func(q *ui.Painter, r ui.Rect) {
			step := r.W / float32(len(trend))
			base := r.Y + r.H - 5
			for i := range 5 {
				y := base - float32(i)*(r.H-10)/4
				q.Line(r.X, y, r.X+r.W, y, 1, s.Palette.Border)
			}
			for i, d := range trend {
				x := r.X + step*(float32(i)+0.5)
				w := min(float32(24), step*.32)
				for j, k := range []string{"newCount", "closedCount"} {
					value := number(d[k])
					if value <= 0 {
						continue
					}
					mid := x + (float32(j)-.5)*(w+2)
					color := accent
					if j == 1 {
						color = completed
					}
					q.Line(mid, base, mid, base-(r.H-10)*float32(value)/float32(peak), w, color)
				}
			}
		})
		ui.Row().Style(line).Children(func() {
			ui.Text(str(trend[0]["date"])).Style(muted)
			grow()
			ui.Text("峰值 " + str(peak)).Style(muted)
			grow()
			ui.Text(str(trend[len(trend)-1]["date"])).Style(muted)
		})
	})
}
func (p *Panel) distribution(item row) {
	statuses := rows(object(item["conversationStats"])["statusDistribution"])
	if len(statuses) > 0 {
		bar(func() {
			for _, r := range statuses {
				label := str(r["label"])
				ui.Text(label+"  "+str(r["count"])).Style(s.Padding(6, 10), s.Background(soft), s.Radius(5))
			}
		})
	}
	stats := object(item["agentStats"])
	if stats != nil {
		fieldLine("客服状态", fmt.Sprintf("在线 %s 人     忙碌 %s 人     离线 %s 人", display(field{}, stats["onlineAgents"]), display(field{}, stats["busyAgents"]), display(field{}, stats["offlineAgents"])))
	}
	ai := object(item["aiStats"])
	if ai != nil && p.can("aiAgent.view") {
		fieldLine("智能体运行", fmt.Sprintf("启用 %s 个     今日检索 %s 次     转人工 %s 次     失败 %s 次", str(ai["enabledAiAgents"]), str(ai["todayKnowledgeRetrieves"]), str(ai["todayAiHandoffCount"]), str(ai["todayAgentRunFailCount"])))
	}
}
func (p *Panel) scheduleResults() {
	summary := object(p.result)
	caption(fmt.Sprintf("共 %d 个班次", number(summary["total"])))
	for _, r := range rows(summary["items"]) {
		ui.Column().Style(surface).Children(func() {
			fieldLine(str(r["teamName"]), str(r["startAt"])+"   至   "+str(r["endAt"]))
			if r["conflict"] == true {
				ui.Text("冲突  " + str(r["conflictReason"])).Style(s.TextColor(statusColor))
			}
		})
	}
}
func (p *Panel) messageResults() {
	m := object(p.result)
	list := rows(m["results"])
	if len(list) == 0 {
		ui.Text("暂无消息").Style(muted)
	}
	for _, r := range list {
		sender := first(r, "senderName", "senderType")
		text := first(r, "content", "messageType")
		if str(r["recalledAt"]) != "" {
			text = "消息已撤回"
		}
		ui.Column().Style(surface).Children(func() {
			ui.Text(sender + "    " + display(field{}, r["sentAt"])).Style(muted)
			ui.Text(text).Style(s.Width(s.Fill))
		})
	}
	if m["hasMore"] == true && str(m["cursor"]) != "" {
		button("更早的消息", func() { p.moreMessages(m) }).Disabled(p.busy)
	}
}
func (p *Panel) versionResults() {
	list, _ := unpack(p.result)
	if len(list) == 0 {
		ui.Text("尚未发布").Style(muted)
	}
	for _, item := range list {
		bar(func() {
			caption("版本 " + str(item["version"]))
			ui.Text(str(item["publishedByName"])).Style(muted)
			ui.Text(display(field{}, item["publishedAt"]))
			grow()
			p.action("查看版本", "aiAgent.view", func() { p.inspect("版本详情", "ai-workflow/version/"+str(item["id"])) })
			p.action("还原此版本", "aiAgent.update", func() {
				p.result = nil
				p.confirm("还原工作流版本", "ai-workflow/restore-version", "aiAgent.update", row{"workflowId": p.detail["id"], "workflowVersionId": item["id"]})
			})
		})
	}
}

func (p *Panel) moreMessages(m row) {
	path := root + "conversation/message_list" + qid("conversationId", number(p.detail["id"])) + "&limit=100&cursor=" + str(number(m["cursor"]))
	p.fetch("GET", path, nil, func(v any) {
		prev, _ := m["results"].([]any)
		next, _ := object(v)["results"].([]any)
		if object(v) == nil {
			return
		}
		object(v)["results"] = append(next, prev...)
		p.show("消息记录", v)
	})
}
