//go:build windows || (darwin && !ios)

package admin

const (
	enabled     = "0=启用|1=禁用"
	queueState  = "1=AI 接待|2=待接入|3=处理中|4=已结束"
	serviceMode = "1=仅 AI|2=仅人工|3=AI 优先"
	ticketState = "pending=待处理|in_progress=处理中|done=已处理"
	schedules   = "0=空闲|1=忙碌"
)

var (
	name       = f("name", "名称", "!")
	note       = f("remark", "备注", "memo")
	desc       = f("description", "描述", "memo")
	state      = f("status", "状态", enabled, "0")
	query      = f("keyword", "关键词")
	searchName = f("name", "名称")
	updated    = f("updatedAt", "更新于")
	created    = f("createdAt", "创建于")
	team       = f("teamId", "客服组", "!id")
	company    = f("companyId", "公司", "id")
	customer   = f("customerId", "客户", "id")
	heading    = f("title", "标题", "!")
	order      = f("sortNo", "顺序", "num")
	agent      = f("aiAgentId", "接待智能体", "!id")

	directory  = f("directoryId", "目录", "id")
	assignee   = f("currentAssigneeId", "负责人", "id")
	owner      = f("currentAssigneeName", "负责人")
	statusName = f("statusName", "状态")
	convState  = f("status", "状态", queueState)
	convID     = f("conversationId", "会话编号", "id")
	svcMode    = f("serviceMode", "接待模式", serviceMode, "2")
	trigger    = f("autoAssignEnabled", "允许自动分配", "bool", "true")
	secretKey  = f("apiKey", "API 密钥", "secret")
	indexState = f("indexStatusName", "索引状态")
)

var groups = []struct {
	name string
	ids  []string
}{
	{"接待中心", []string{"dashboard", "conversation", "ticket", "reception/report"}},
	{"客户管理", []string{"customer", "company", "tag"}},
	{"接待配置", []string{"quick-reply", "agent", "agent-team-schedule", "reception/policy", "channel"}},
	{"账号与权限", []string{"user", "role", "permission"}},
	{"扩展管理", []string{"channel/wxwork/outbox/failed", "knowledge-base", "ai-config", "ai-agent", "ai-workflow", "skill-definition", "mcp", "ai-workflow/run", "agent-run"}},
}

func catalog() map[string]resource {
	out := map[string]resource{}
	add := func(path, label, perm, flags string, cols, form, filters []field) {
		d := resource{path: path, label: label, perm: perm, columns: cols, form: form, filters: filters}
		for _, flag := range flags {
			switch flag {
			case 's':
				d.status = true
			case 'd':
				d.del = true
			case 'o':
				d.sort = true
			case 'n':
				d.noDetail = true
			}
		}
		out[path] = d
	}
	add("dashboard", "工作总览", "", "", nil, nil, nil)
	add("desk", "客服会话", "conversation", "", nil, nil, nil)
	add("ticket", "工单", "ticket", "", fields(f("ticketNo", "工单号"), heading, owner, f("status", "状态", ticketState), updated),
		fields(heading, desc, customer, convID, f("channel", "来源渠道"), f("tagIds", "标签", "ids"), assignee),
		fields(query, f("status", "状态", ticketState), assignee, customer, convID, f("tagId", "标签 ID", "id"), f("staleHours", "未处理小时数", "num")))
	add("ticket/view", "工单视图", "ticket", "n", fields(name, order), nil, nil)
	add("conversation", "会话监控", "conversation", "", fields(f("customerName", "客户"), f("lastMessageSummary", "最近消息"), owner, convState, f("lastActiveAt", "最近活动")),
		nil, fields(query, convState, svcMode, assignee, f("tagId", "标签 ID", "id")))
	add("customer", "客户", "customer", "sd", fields(name, f("primaryMobile", "手机"), f("primaryEmail", "邮箱"), state, f("lastActiveAt", "最近活动")),
		fields(name, f("gender", "性别", "0=未设置|1=男|2=女", "0"), company, f("primaryMobile", "手机号"), f("primaryEmail", "邮箱"), note), fields(query, state, company))
	add("customer-contact", "联系方式", "customer", "dn", fields(f("contactType", "类型"), f("contactValue", "联系方式"), f("isPrimary", "主要"), state),
		fields(f("contactType", "类型", "mobile=手机|email=邮箱|other=其他", "mobile"), f("contactValue", "联系方式", "!"), f("isPrimary", "主要联系方式", "bool"), f("isVerified", "已核实", "bool"), f("source", "来源", "", "manual"), state, note), nil)
	add("company", "公司", "company", "sd", fields(name, f("code", "公司编码"), state, note), fields(name, f("code", "公司编码"), note), fields(searchName, f("code", "公司编码"), state))
	add("tag", "分类标签", "tag", "sdo", fields(name, f("parentId", "上级分类"), order, state, note), fields(name, f("parentId", "上级分类", "id"), note), fields(searchName, state))
	add("quick-reply", "快捷回复", "quickReply", "d", fields(heading, f("groupName", "分类"), f("content", "内容"), state, order), fields(f("groupName", "分类"), heading, f("content", "回复内容", "!memo"), state, order), fields(f("title", "标题"), f("groupName", "分类"), state))
	add("agent", "人工客服", "agent", "d", fields(f("displayName", "客服名"), f("teamName", "所属组"), f("serviceStatus", "状态", schedules), f("maxConcurrentCount", "并发上限"), trigger),
		fields(f("userId", "账号", "!id"), team, f("agentCode", "工号"), f("displayName", "展示名", "!"), f("avatar", "头像素材或地址"), f("serviceStatus", "接待状态", schedules, "0"), f("maxConcurrentCount", "最大并发", "!id", "20"), f("priorityLevel", "优先级", "num", "1"), trigger, f("receiveOfflineMessage", "离线接收", "bool"), note), fields(f("displayName", "客服名称"), team, f("agentCode", "工号"), f("serviceStatus", "状态", schedules)))
	add("agent-team", "客服组", "agentTeam", "d", fields(name, f("leaderNickname", "组长"), state, desc), fields(name, f("leaderUserId", "组长", "id"), state, desc, note), fields(searchName, state))
	add("agent-team-schedule", "排班", "agentTeamSchedule", "d", fields(f("teamName", "客服组"), f("startAt", "开始时间"), f("endAt", "结束时间"), note),
		fields(team, f("startAt", "开始时间", "!datetime"), f("endAt", "结束时间", "!datetime"), note), fields(team))
	add("channel", "接入渠道", "channel", "sd", fields(name, f("channelType", "类型"), f("aiAgentName", "接待智能体"), f("aiAgentRolloutPercent", "发布比例"), state),
		fields(name, f("channelType", "类型", "web=网页|wechat_mp=微信公众号|wxwork_kf=企业微信|telegram=Telegram|zalo_oa=Zalo|slack=Slack|discord=Discord|lark=飞书|email=邮件", "web"), agent, f("aiAgentRolloutPercent", "发布比例 %", "num", "100"), state, f("configJson", "渠道设置", "config", "{}"), note), fields(searchName, state))
	add("user", "用户", "user", "sd", fields(f("username", "账号"), f("nickname", "昵称"), f("email", "邮箱"), state, f("lastLoginAt", "最近登录")), fields(f("username", "账号", "!"), f("nickname", "昵称", "!"), f("avatar", "头像素材或地址"), f("mobile", "手机"), f("email", "邮箱"), f("roleIds", "角色", "ids"), note), fields(f("username", "账号"), f("nickname", "昵称"), state))
	add("role", "角色", "role", "sdo", fields(name, f("code", "角色编码"), state, order), fields(name, f("code", "角色编码", "!"), order, note), fields(f("code", "角色编码"), state))
	add("permission", "权限", "permission", "", fields(name, f("code", "权限代码"), f("groupName", "权限组"), f("method", "方式"), state), nil, fields(query, f("groupName", "权限组"), state))
	add("reception/policy", "接待策略", "admin", "n", nil, fields(f("mode", "值班方式", "manual=手动上下班|fixed=每周固定时段|schedule=按排班", "manual"), f("start", "开始时间", "clock", "09:00"), f("end", "结束时间", "clock", "18:00"), f("weekdays", "工作日 · 1–6 表示周一至周六，0 表示周日", "!", "12345"), f("handoff", "下班交接", "keep=保留原会话|auto=自动交接|manual=手动交接", "keep"), f("offline", "无人值班", "leave=允许留言|queue=排队等待|wechat=引导微信", "leave"), f("offlineText", "离线提示", "memo"), f("wechat", "微信联系方式"), f("timeoutSeconds", "未回复提醒（秒）", "num", "60"), f("supervisorSeconds", "主管提醒（秒，0 关闭）", "num", "0"), f("capacity", "默认并发上限", "!id", "20"), f("disconnectSeconds", "离线暂停派单（秒）", "num", "180"), f("summary", "重连后汇总提醒", "bool", "true")), nil)
	add("reception/report", "接待报表", "admin", "n", fields(f("name", "客服"), f("received", "接待数"), f("unreplied", "待回复"), f("overdue", "超时数"), f("firstReplySeconds", "平均首响")), nil, nil)
	add("channel/wxwork/outbox/failed", "企微发件箱", "wxworkOutbox", "n", fields(convID, f("messageId", "消息"), f("retryCount", "重试次数"), f("lastError", "失败原因"), updated), nil, fields(convID, f("sendStatus", "投递状态", "failed=失败|ignored=已忽略|all=全部")))
	add("knowledge-base", "知识库", "knowledgeBase", "do", fields(name, f("knowledgeTypeName", "类型"), f("documentCount", "文档"), f("faqCount", "问答"), updated), fields(name, desc, f("knowledgeType", "知识类型", "document=文档|faq=问答", "document"), f("defaultTopK", "候选条数", "num", "6"), f("defaultScoreThreshold", "最低得分", "float", "0.5"), f("defaultRerankLimit", "重排条数", "num", "3"), f("chunkProvider", "分段方式", "structured=结构化|fixed=固定|semantic=语义|faq=问答", "structured"), f("chunkTargetTokens", "分段目标", "num"), f("chunkMaxTokens", "分段上限", "num"), f("chunkOverlapTokens", "重叠长度", "num"), f("answerMode", "回答模式", "1=严格|2=辅助", "1"), note), fields(searchName))
	add("knowledge-directory", "目录", "knowledgeBase", "don", fields(name, f("parentId", "上级目录"), note), fields(name, f("parentId", "上级目录", "id"), note), nil)
	add("knowledge-document", "文档", "knowledgeDocument", "d", fields(heading, f("directoryName", "目录"), indexState, updated), fields(directory, heading, f("contentType", "格式", "markdown=Markdown|html=HTML", "markdown"), f("content", "正文", "!memo")), fields(f("title", "标题"), directory))
	add("knowledge-faq", "常见问题", "knowledgeFAQ", "d", fields(f("question", "问题"), f("answer", "答案"), indexState, updated), fields(directory, f("question", "问题", "!"), f("answer", "答案", "!memo"), f("similarQuestions", "相似问题", "lines"), note), fields(f("question", "问题"), directory))
	add("knowledge-retrieve-log", "检索记录", "knowledgeDocument", "", fields(f("question", "问题"), statusName, created), nil, fields(f("question", "问题")))
	add("ai-config", "模型", "aiConfig", "sdo", fields(name, f("provider", "供应商"), f("modelName", "模型"), f("modelType", "用途"), state), fields(name, f("provider", "供应商", "", "openai"), f("baseUrl", "服务地址", "!"), secretKey, f("modelType", "用途", "llm=对话模型|embedding=向量模型|rerank=重排模型", "llm"), f("modelName", "模型 ID", "!"), f("dimension", "向量维度", "num"), f("maxContextTokens", "最大上下文", "num"), f("maxOutputTokens", "最大输出", "num"), f("timeoutMs", "超时（毫秒）", "num", "30000"), f("maxRetryCount", "最大重试", "num"), f("rpmLimit", "每分钟请求数", "num"), f("tpmLimit", "每分钟词元数", "num"), note), fields(searchName, state))
	add("ai-agent", "智能体", "aiAgent", "sdo", fields(name, f("aiConfigName", "模型"), svcMode, state, f("rolloutPercent", "发布比例")), fields(name, desc, f("aiConfigId", "模型配置", "!id"), svcMode, f("teamIds", "客服组", "ids"), f("welcomeMessage", "欢迎语", "memo"), f("systemPrompt", "系统提示词", "memo"), f("maxSteps", "最大步骤", "num", "6"), f("contextWindow", "上下文窗口", "num"), f("replyTimeoutSeconds", "回复超时（秒）", "num", "60"), f("rolloutPercent", "发布比例 %", "num", "100"), f("handoffMode", "转人工", "1=待接入池|2=默认客服组|3=继续接待并提醒", "1"), f("fallbackMode", "知识不足", "1=直接说明|2=建议重试|3=转人工", "3"), f("fallbackMessage", "兜底提示", "memo"), f("knowledgeBaseIds", "知识库", "ids"), f("skillIds", "技能", "ids"), f("toolPolicy", "工具策略", "memo"), f("knowledgePolicy", "知识策略", "memo"), f("mcpTools", "MCP 工具", "array", "[]"), f("workflowBindings", "工作流绑定", "array", "[]")), fields(searchName, state))
	add("ai-workflow", "工作流", "aiAgent", "d", fields(name, desc, f("publishedVersionId", "发布版本"), updated), fields(name, desc, f("definition", "流程定义", "!json")), fields(searchName))
	add("skill-definition", "技能", "skillDefinition", "sd", fields(name, desc, statusName, updated), fields(name, desc, f("instruction", "指令", "!memo"), f("examples", "示例", "lines"), f("toolWhitelist", "工具白名单", "lines"), note), fields(searchName, f("status", "状态", enabled+"|2=已删除")))
	add("mcp", "MCP 服务", "mcp", "n", fields(f("code", "服务"), f("enabled", "启用"), f("timeoutMs", "超时（毫秒）")), nil, nil)
	add("ai-workflow/run", "工作流运行记录", "aiAgent", "", fields(f("workflowName", "流程"), convID, statusName, f("durationMs", "耗时（毫秒）"), created), nil, fields(f("workflowId", "工作流 ID", "id"), convID))
	add("agent-run", "智能体运行记录", "aiAgent", "", fields(agent, convID, f("status", "状态"), f("durationMs", "耗时（毫秒）"), created), nil, fields(agent, convID))
	return out
}
