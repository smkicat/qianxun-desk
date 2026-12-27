//go:build windows || (darwin && !ios)

package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// This fixture accepts only expected dashboard requests. It never opens a
// network connection and fails if a test accidentally posts another action.
type testAPI struct {
	managementAPI
	allow   []string
	admin   bool
	request func(method, path string, body row) (any, error)
}

func (c testAPI) Context() context.Context { return context.Background() }
func (c testAPI) IsAdmin() bool            { return c.admin }
func (c testAPI) Has(code string) bool     { return code == "" || slices.Contains(c.allow, code) }
func (c testAPI) UserID() int64            { return 42 }
func (c testAPI) Do(ctx context.Context, method, path string, body, out any) error {
	v, err := c.request(method, path, object(body))
	if err != nil {
		return err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}
func waitPanel(t *testing.T, p *Panel, tt *ui.Tester) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for p.busy && time.Now().Before(deadline) {
		runtime.Gosched()
		tt.Frame()
	}
	tt.Frame()
	if p.busy || p.failed {
		t.Fatalf("request failed or timed out: %v", p.message.Peek())
	}
}
func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v (%v)", label, err, tt.Texts())
	}
	tt.Frame()
}
func TestMonitorTakeoverAndAccess(t *testing.T) {
	var opened int64
	item := row{"id": 17, "customerName": "客户甲", "status": 3, "currentAssigneeId": 99, "lastMessageSummary": "发票咨询"}
	c := testAPI{allow: []string{"conversation.view", "conversation.transfer"}, admin: true}
	writes := make(chan row, 1)
	c.request = func(m, path string, body row) (any, error) {
		switch {
		case strings.HasPrefix(path, root+"dashboard/overview?"):
			return row{"summary": row{"todayNewConversations": 1}}, nil
		case strings.HasPrefix(path, root+"conversation/list?"):
			return row{"results": []row{item}, "page": row{"total": 1}}, nil
		case path == root+"conversation/17":
			return item, nil
		case m == "POST" && path == root+"conversation/transfer":
			writes <- body
			return nil, nil
		default:
			return nil, fmt.Errorf("unexpected: %s", path)
		}
	}
	p := New(nil, func(id int64) { opened = id }, func() {})
	p.c = c
	tt := ui.NewTester(p.View, 1210, 820)
	defer tt.Close()
	waitPanel(t, p, tt)
	if tt.HasExactText("用户") || tt.HasExactText("工单") {
		t.Fatal("unpermitted menus exposed")
	}
	click(t, tt, "会话监控")
	waitPanel(t, p, tt)
	if !tt.HasText("客户甲") {
		t.Fatalf("missing row: %v", tt.Texts())
	}
	click(t, tt, "详情")
	waitPanel(t, p, tt)
	click(t, tt, "由我接管")
	if len(writes) > 0 {
		t.Fatal("wrote without confirmation")
	}
	click(t, tt, "确认由我接管")
	waitPanel(t, p, tt)
	if len(writes) != 1 || opened != 17 {
		t.Fatalf("takeover writes=%d open=%d", len(writes), opened)
	}
	payload := <-writes
	if number(payload["toUserId"]) != 42 || number(payload["conversationId"]) != 17 || number(payload["expectedAssigneeId"]) != 99 {
		t.Fatalf("wrong takeover payload: %v", payload)
	}
}
func TestDraftVersionZeroAndFailure(t *testing.T) {
	catalog := catalog()
	tt := ui.NewTester(func() {
		e := &editor{path: "reception/update", fixed: row{"version": 0}, fields: catalog["reception/policy"].form, signals: map[string]*ui.Signal[string]{}}
		for _, x := range e.fields {
			e.signals[x.key] = ui.NewSignal(x.initial)
		}
		e.signals["summary"].Set("false")
		e.signals["timeoutSeconds"].Set("0")
		m, err := e.body()
		if err != nil || m["version"] != 0 || m["summary"] != false || m["timeoutSeconds"] != int64(0) {
			t.Errorf("policy data: %v %v", m, err)
		}
		e.signals["weekdays"].Set("x")
		if _, err := e.body(); err == nil {
			t.Error("invalid weekdays accepted")
		}
	}, 920, 720)
	tt.Close()
}

func TestGraphKeepsExtensions(t *testing.T) {
	initial := []byte(`{"schemaVersion":2,"nodes":[{"id":"start","type":"start","meta":{"position":{"x":-120,"y":22}},"data":{"title":"开始","extension":{"value":987654321012345678}}},{"id":"end","type":"end","data":{"title":"结束"}}],"edges":[],"globalVariable":{"ext":true},"annotations":[{"id":"note1"}]}`)
	v, err := jsonValue(initial)
	if err != nil {
		t.Fatal(err)
	}
	w := workflow{graph: object(v)}
	if err := w.connect("start", "end", "out", ""); err != nil {
		t.Fatal(err)
	}
	if err := w.connect("start", "end", "out", ""); err == nil {
		t.Fatal("accepted duplicate connection")
	}
	if err := w.connect("start", "missing", "", ""); err == nil {
		t.Fatal("connected a missing node")
	}
	tt := ui.NewTester(func() {
		w.property = ui.NewSignal("")
		w.target = ui.NewSignal("")
		w.selectNode("start")
		w.property.Set(strings.ReplaceAll(w.property.Peek(), "开始", "修改标题"))
		if err := w.apply(); err != nil {
			t.Error(err)
		}
	}, 900, 640)
	defer tt.Close()
	after, err := jsonValue([]byte(pretty(w.graph)))
	if err != nil {
		t.Fatal(err)
	}
	keep := object(rows(object(after)["nodes"])[0]["data"])
	if str(object(keep["extension"])["value"]) != "987654321012345678" || str(keep["title"]) != "修改标题" || object(after)["annotations"] == nil || object(after)["globalVariable"] == nil {
		t.Fatal("lost extension or annotation")
	}
	if !reflect.DeepEqual(rows(object(after)["edges"])[0], row{"sourceNodeID": "start", "targetNodeID": "end", "sourcePortID": "out"}) {
		t.Fatal("lost edge endpoints")
	}
}
func TestCustomerListAndEditorTypes(t *testing.T) {
	method, path, payload := catalog()["customer"].listRequest(2, row{"status": 0, "keyword": "张"})
	if method != "POST" || path != root+"customer/list" || object(payload)["page"] != 2 || object(payload)["status"] != 0 {
		t.Fatal("invalid customer list contract")
	}
	if v, e := f("ids", "客服组", "!ids").parse("1, 2，1"); e != nil || !slices.Equal(v.([]int64), []int64{1, 2}) {
		t.Fatal("invalid multi-selection")
	}
	if _, err := f("weekdays", "日期", "weekdays").parse("0, 1"); err == nil {
		t.Fatal("invalid weekday")
	}
	if str(redacted(row{"auth": row{"apiKey": "excluded", "name": "保留"}})) != `{"auth":{"name":"保留"}}` {
		t.Fatal("missing nested redaction")
	}
}
func TestRejectedWritePreservesDraft(t *testing.T) {
	c := testAPI{allow: []string{"quickReply.view", "quickReply.create"}}
	c.request = func(m, path string, b row) (any, error) {
		if m == "POST" {
			return nil, errors.New("分类已改变")
		}
		if strings.HasPrefix(path, root+"dashboard/") {
			return row{}, nil
		}
		return row{"results": []row{}}, nil
	}
	p := New(nil, nil, func() {})
	p.c = c
	tt := ui.NewTester(p.View, 1220, 1010)
	defer tt.Close()
	waitPanel(t, p, tt)
	click(t, tt, "快捷回复")
	waitPanel(t, p, tt)
	click(t, tt, "新建")
	if p.editor == nil {
		t.Fatal("form missing")
	}
	e := p.editor
	e.signals["title"].Set("售后")
	e.signals["content"].Set("需要帮助")
	click(t, tt, "检查并保存")
	click(t, tt, "确认新建快捷回复")
	deadline := time.Now().Add(3 * time.Second)
	for p.busy && time.Now().Before(deadline) {
		runtime.Gosched()
		tt.Frame()
	}
	tt.Frame()
	if !p.failed || p.editor != e || e.signals["content"].Peek() != "需要帮助" {
		t.Fatal("failed write lost draft")
	}
}

func TestPolicyReportAndSchedule(t *testing.T) {
	policy := row{"version": 0, "mode": "manual", "start": "09:00", "end": "18:00", "weekdays": "12345", "handoff": "keep", "offline": "leave", "disconnectSeconds": 180, "summary": true, "capacity": 20, "timeoutSeconds": 60}
	received := make(chan row, 3)
	c := testAPI{admin: true, allow: []string{"conversation.view", "agentTeamSchedule.view", "agentTeamSchedule.batchGenerate"}}
	c.request = func(method, path string, body row) (any, error) {
		switch {
		case strings.HasPrefix(path, root+"dashboard/overview?"):
			return row{"summary": row{"todayNewConversations": 4}, "conversationStats": row{"trend": []row{{"date": "2026-12-01", "newCount": 3, "closedCount": 1}}}}, nil
		case strings.HasPrefix(path, root+"reception/policy?"):
			return policy, nil
		case path == root+"reception/update" && method == "POST":
			received <- body
			return body, nil
		case strings.HasPrefix(path, root+"reception/report?"):
			return row{"rows": []row{{"userId": 41, "name": "郑甲", "received": 11, "unreplied": 6, "overdue": 1, "firstReplySeconds": 2}, {"userId": 42, "name": "王乙", "received": 31, "unreplied": 1, "overdue": 0, "firstReplySeconds": 4}}}, nil
		case strings.HasPrefix(path, root+"agent-team-schedule/list"):
			return row{"results": []row{}}, nil
		case path == root+"agent-team-schedule/batch_preview":
			return row{"total": 1, "conflict": true, "items": []row{{"conflict": true, "conflictReason": "已有排班"}}}, nil
		default:
			return nil, fmt.Errorf("unexpected request: %s", path)
		}
	}
	p := New(nil, nil, func() {})
	p.c = c
	tt := ui.NewTester(p.View, 1250, 900)
	defer tt.Close()
	waitPanel(t, p, tt)
	click(t, tt, "接待策略")
	waitPanel(t, p, tt)
	click(t, tt, "调整策略")
	p.editor.signals["timeoutSeconds"].Set("90")
	click(t, tt, "检查并保存")
	click(t, tt, "确认调整接待策略")
	waitPanel(t, p, tt)
	select {
	case b := <-received:
		if number(b["timeoutSeconds"]) != 90 || str(b["version"]) != "0" || b["summary"] != true {
			t.Fatal("wrong policy update")
		}
	default:
		t.Fatal("no update")
	}
	click(t, tt, "接待报表")
	waitPanel(t, p, tt)
	if path := os.Getenv("QX_NATIVE_WINDOW_TEST_DIR"); path != "" {
		f, err := os.Create(filepath.Join(path, "report.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	if !tt.HasExactText("42 次") || !tt.HasExactText("7 次") || !tt.HasExactText("1 次") || tt.HasExactText("下一页") {
		t.Fatal("aggregate missing", tt.Texts())
	}
	p.inputs["operator"].Set("王乙")
	click(t, tt, "筛选")
	waitPanel(t, p, tt)
	if !tt.HasExactText("31 次") || tt.HasText("郑甲") {
		t.Fatal("operator filter incorrect")
	}
	click(t, tt, "自定义")
	p.inputs["days"].Set("367")
	click(t, tt, "筛选")
	if !tt.HasText("统计天数范围") {
		t.Fatal(tt.Texts())
	}
	p.inputs["days"].Set("12")
	click(t, tt, "筛选")
	waitPanel(t, p, tt)
	if number(p.filters["days"]) != 12 || !tt.HasText("王乙") {
		t.Fatal("custom period lost operator filter")
	}
	click(t, tt, "近 30 天")
	waitPanel(t, p, tt)
	if number(p.filters["days"]) != 30 || tt.HasText("郑甲") {
		t.Fatal("preset lost filter")
	}
	click(t, tt, "排班")
	waitPanel(t, p, tt)
	click(t, tt, "批量排班")
	p.editor.signals["teamIds"].Set("1")
	click(t, tt, "预览排班")
	waitPanel(t, p, tt)
	if tt.HasExactText("确认执行") || !tt.HasText("已有排班") {
		t.Fatal("conflicting batch allowed", tt.Texts())
	}
}

func TestWorkflowTemplateDragAndSave(t *testing.T) {
	draft := row{"schemaVersion": 2, "nodes": []row{
		{"id": "a", "type": "start", "data": row{"title": "开始", "extraField": row{"mustSurvive": "保留"}}, "meta": row{"position": row{"x": 0, "y": 0}}},
		{"id": "b", "type": "end", "data": row{"title": "结束"}, "meta": row{"position": row{"x": 370, "y": 0}}}},
		"edges": []row{{"sourceNodeID": "a", "targetNodeID": "b"}}}
	created := make(chan row, 1)
	c := testAPI{allow: []string{"aiAgent.view", "aiAgent.create"}}
	c.request = func(method, path string, body row) (any, error) {
		switch {
		case strings.HasPrefix(path, root+"dashboard/overview"):
			return row{}, nil
		case strings.HasPrefix(path, root+"ai-workflow/list"):
			return row{"results": []row{}}, nil
		case path == root+"ai-workflow/template/list":
			return []row{{"code": "intro", "name": "受理咨询", "definition": draft}}, nil
		case path == root+"ai-workflow/node-spec/list":
			return []row{{"type": "message", "title": "发送文本"}}, nil
		case path == root+"ai-workflow/validate":
			return row{"valid": true}, nil
		case path == root+"ai-workflow/create":
			created <- body
			return row{"id": 51}, nil
		default:
			return nil, fmt.Errorf("unexpected request: %s", path)
		}
	}
	p := New(nil, nil, func() {})
	p.c = c
	tt := ui.NewTester(p.View, 1160, 850)
	defer tt.Close()
	waitPanel(t, p, tt)
	click(t, tt, "工作流")
	waitPanel(t, p, tt)
	click(t, tt, "从模板新建")
	waitPanel(t, p, tt)
	click(t, tt, "使用模板")
	waitPanel(t, p, tt)
	rect, ok := tt.Find("开始")
	if !ok {
		t.Fatal("missing graph", tt.Texts())
	}
	start := ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2}
	tt.Drag(start, ui.Point{X: start.X + 20, Y: start.Y + 36})
	tt.Frame()
	w := p.editor.flow
	if _, y := pos(w.node("a")); y == 0 {
		t.Error("node did not move")
	}
	w.nodeName.Set("服务开始")
	click(t, tt, "应用属性")
	click(t, tt, "校验流程")
	waitPanel(t, p, tt)
	if !tt.HasText("校验通过") {
		t.Fatal("missing validation result")
	}
	click(t, tt, "保存草稿")
	click(t, tt, "确认保存流程草稿")
	waitPanel(t, p, tt)
	if len(created) != 1 {
		t.Fatal("expected one saved workflow")
	}
	value := <-created
	data := object(rows(object(value["definition"])["nodes"])[0]["data"])
	if str(data["title"]) != "服务开始" || object(data["extraField"])["mustSurvive"] != "保留" {
		t.Fatal("node data changed", data)
	}
}

func TestScheduleRoundTripAndSortPayloads(t *testing.T) {
	panel := &Panel{c: testAPI{allow: []string{"agentTeamSchedule.update"}}, d: catalog()["agent-team-schedule"]}
	tt := ui.NewTester(func() {
		panel.message = ui.NewSignal("")
		panel.revision = ui.NewSignal(0)
		panel.detail = row{"id": 9, "teamId": 4, "startAt": "2026-12-26 09:30:00", "endAt": "2026-12-26 17:30:00", "remark": "晚班"}
		panel.editResource(false)
		body, err := panel.editor.body()
		if err != nil || body["startAt"] != "2026-12-26T09:30" || body["endAt"] != "2026-12-26T17:30" {
			t.Errorf("schedule update does not accept server dates: %v", err)
		}
	}, 920, 640)
	defer tt.Close()
	ordered := []int64{45, 39}
	if got := requestBody("role/update_sort", row{"ids": ordered}); !reflect.DeepEqual(got, ordered) {
		t.Error("expected bare id array")
	}
	dir := row{"ids": ordered, "knowledgeBaseId": 3, "parentId": 2}
	if got := requestBody("knowledge-directory/update_sort", dir); !reflect.DeepEqual(got, dir) {
		t.Error("lost parent scope")
	}
}
func TestRoleEditingKeepsExistingGrants(t *testing.T) {
	writes := make(chan row, 1)
	c := testAPI{allow: []string{"role.view", "role.assignPermission", "permission.view"}}
	c.request = func(method, path string, body row) (any, error) {
		switch {
		case strings.HasPrefix(path, root+"dashboard/overview"):
			return row{}, nil
		case strings.HasPrefix(path, root+"role/list?"):
			return row{"results": []row{{"id": 8, "name": "值班人员", "canEditPermissions": true}}}, nil
		case path == root+"role/8":
			return row{"id": 8, "name": "值班人员", "canEditPermissions": false, "permissions": []string{"customer.view", "ticket.view"}}, nil
		case strings.HasPrefix(path, root+"permission/list?"):
			return row{"results": []row{{"code": "customer.view", "id": 36}, {"code": "ticket.view", "id": 19}}, "page": row{"total": 2}}, nil
		case path == root+"role/assign_permission":
			writes <- body
			return nil, nil
		default:
			return nil, fmt.Errorf("unexpected request: %s", path)
		}
	}
	p := New(nil, nil, func() {})
	p.c = c
	tt := ui.NewTester(p.View, 1110, 768)
	defer tt.Close()
	waitPanel(t, p, tt)
	click(t, tt, "角色")
	waitPanel(t, p, tt)
	click(t, tt, "详情")
	waitPanel(t, p, tt)
	click(t, tt, "配置权限")
	waitPanel(t, p, tt)
	click(t, tt, "检查并保存")
	click(t, tt, "确认配置权限")
	waitPanel(t, p, tt)
	if len(writes) != 1 {
		t.Fatal("expected one assignment")
	}
	body := <-writes
	if !reflect.DeepEqual(body["permissionIds"], []int64{36, 19}) || number(body["roleId"]) != 8 {
		t.Fatal("existing grants lost")
	}
}

func TestEmptyAPIResultsStayEmpty(t *testing.T) {
	for _, raw := range []string{`{"results":null,"page":{"total":0}}`, `{"rows":null}`, `{"results":[],"page":{"total":0}}`, `[]`, `null`} {
		v, err := jsonValue([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		list, total := unpack(v)
		if len(list) != 0 || total != 0 {
			t.Fatalf("empty list rendered a phantom row for %s", raw)
		}
	}
	pol, total := unpack(row{"version": 0, "mode": "manual"})
	if len(pol) != 1 || total != 1 {
		t.Fatal("policy should remain a single editable record")
	}
}
