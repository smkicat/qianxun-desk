//go:build windows || (darwin && !ios)

package admin

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The entire upstream definition is retained. Graph edits touch only selected
// properties, including when the server sends newer node data or nested blocks.
type workflow struct {
	graph                                row
	specs                                []row
	current                              string
	target, sourcePort, targetPort, kind *ui.Signal[string]
	property                             *ui.Signal[string]
	nodeName                             *ui.Signal[string]
	beforeName                           string
	undoSnapshot                         string
	stage                                string
	before                               string
}

func (p *Panel) workflowForm(r, fixed row, op string) {
	perm := p.d.allowed(op)
	p.fetch("GET", root+"ai-workflow/node-spec/list", nil, func(v any) {
		copy, err := jsonValue([]byte(str(r["definition"])))
		if err != nil || object(copy) == nil {
			p.alert("无法加载流程定义")
			return
		}
		p.edit("保存流程草稿", "ai-workflow/"+op, perm, p.d.form, r, fixed)
		w := &workflow{graph: object(copy), specs: rows(v), target: ui.NewSignal(""), sourcePort: ui.NewSignal(""), targetPort: ui.NewSignal(""), kind: ui.NewSignal(""), property: ui.NewSignal("")}
		if p.editor == nil {
			return
		}
		p.editor.flow = w
		if nodes := rows(w.graph["nodes"]); len(nodes) > 0 {
			w.selectNode(str(nodes[0]["id"]))
		}
		for _, spec := range w.specs {
			if !slices.Contains([]string{"start", "end"}, str(spec["type"])) {
				w.kind.Set(str(spec["type"]))
				break
			}
		}
		p.redraw()
	})
}
func (w *workflow) node(id string) row {
	for _, r := range rows(w.graph["nodes"]) {
		if str(r["id"]) == id {
			return r
		}
	}
	return nil
}
func (w *workflow) selectNode(id string) {
	w.current = id
	w.beforeName = str(object(w.node(id)["data"])["title"])
	w.nodeName = ui.NewSignal(w.beforeName)
	w.before = pretty(w.node(id))
	w.property.Set(w.before)
	w.target.Set("")
}
func (w *workflow) apply() error {
	if w.current == "" || w.before == w.property.Peek() && w.nodeName.Peek() == w.beforeName {
		return nil
	}
	v, err := jsonValue([]byte(w.property.Peek()))
	r := object(v)
	if err != nil || r == nil || str(r["id"]) != w.current || str(r["type"]) == "" || object(r["data"]) == nil {
		return errors.New("节点属性必须保留原编号、类型和数据")
	}
	nodes, _ := w.graph["nodes"].([]any)
	for i, n := range nodes {
		if str(object(n)["id"]) == w.current {
			if w.nodeName.Peek() != w.beforeName {
				object(r["data"])["title"] = w.nodeName.Peek()
			}
			nodes[i] = r
			w.beforeName = str(object(r["data"])["title"])
			w.nodeName.Set(w.beforeName)
			w.before = pretty(r)
			w.property.Set(w.before)
			return nil
		}
	}
	return errors.New("节点已移除")
}
func (w *workflow) add(spec row) {
	nodes, _ := w.graph["nodes"].([]any)
	id := "node_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	data := row{"title": spec["title"]}
	if v := spec["defaultInputs"]; v != nil {
		data["inputsValues"] = v
	}
	node := row{"id": id, "type": spec["type"], "data": data, "meta": row{"position": row{"x": len(nodes) % 4 * 250, "y": len(nodes)/4*150 + 180}}}
	w.graph["nodes"] = append(nodes, node)
	w.selectNode(id)
}
func (w *workflow) remove(id string) {
	nodes, _ := w.graph["nodes"].([]any)
	edges, _ := w.graph["edges"].([]any)
	w.graph["nodes"] = slices.DeleteFunc(nodes, func(v any) bool { return object(v)["id"] == id })
	w.graph["edges"] = slices.DeleteFunc(edges, func(v any) bool { e := object(v); return e["sourceNodeID"] == id || e["targetNodeID"] == id })
	w.selectNode("")
}
func (w *workflow) connect(source, target, out, in string) error {
	if source == target || w.node(source) == nil || w.node(target) == nil {
		return errors.New("请选择不同的起点与目标节点")
	}
	edges, _ := w.graph["edges"].([]any)
	for _, v := range edges {
		e := object(v)
		if e["sourceNodeID"] == source && e["targetNodeID"] == target && str(e["sourcePortID"]) == out && str(e["targetPortID"]) == in {
			return errors.New("这条连线已经存在")
		}
	}
	edge := row{"sourceNodeID": source, "targetNodeID": target}
	if out != "" {
		edge["sourcePortID"] = out
	}
	if in != "" {
		edge["targetPortID"] = in
	}
	w.graph["edges"] = append(edges, edge)
	return nil
}
func (p *Panel) workflowView(e *editor) {
	w := e.flow
	syncDraft := func() bool {
		if w.stage == "source" {
			v, err := jsonValue([]byte(e.signals["definition"].Peek()))
			if err != nil || object(v) == nil || object(v)["nodes"] == nil {
				p.alert("请检查流程定义和节点列表")
				return false
			}
			w.graph = object(v)
			if w.node(w.current) == nil {
				w.current = ""
			}
			w.selectNode(w.current)
		} else {
			if err := w.apply(); err != nil {
				p.alert(err.Error())
				return false
			}
			e.signals["definition"].Set(pretty(w.graph))
		}
		p.alert("")
		return true
	}
	bar(func() {
		button("取消", p.pop).Disabled(p.busy)
		action := "编辑完整定义"
		if w.stage == "source" {
			action = "返回画布"
		}
		button(action, func() {
			if syncDraft() {
				if w.stage == "source" {
					w.stage = ""
				} else {
					w.stage = "source"
				}
				p.redraw()
			}
		}).Disabled(p.busy)
		grow()
		button("校验流程", func() {
			if !syncDraft() {
				return
			}
			p.write("ai-workflow/validate", e.permission, row{"definition": w.graph}, func(v any) {
				if object(v)["valid"] == true {
					p.alert("校验通过")
				} else {
					p.show("校验结果", v)
				}
			})
		}).Disabled(p.busy)
		primary("保存草稿", func() {
			if syncDraft() {
				p.submit()
			}
		}).Disabled(p.busy)
	})
	ui.Row().Style(line).Children(func() {
		ui.TextInput(e.signals["name"]).Label("流程名称").Placeholder("流程名称").Style(s.Width(200))
		ui.TextInput(e.signals["description"]).Label("描述").Placeholder("流程描述").Style(s.Grow(1))
	})
	if w.stage == "source" {
		ui.TextArea(e.signals["definition"]).Label("流程定义").Style(s.Width(s.Fill), s.Grow(1))
		return
	}
	var types, ids []string
	labels := map[string]string{}
	for _, spec := range w.specs {
		key := str(spec["type"])
		types = append(types, key)
		labels[key] = first(spec, "title", "type")
	}
	names := map[string]string{"": "选择目标节点"}
	for _, n := range rows(w.graph["nodes"]) {
		id := str(n["id"])
		if id != w.current {
			ids = append(ids, id)
		}
		names[id] = nodeTitle(n)
	}
	bar(func() {
		if len(types) > 0 {
			ui.SelectNamed(w.kind, types, func(id string) string { return labels[id] }).Label("节点类型").Style(s.Width(148))
			button("添加节点", func() {
				if !syncDraft() {
					return
				}
				for _, spec := range w.specs {
					if spec["type"] == w.kind.Peek() {
						w.undoSnapshot = pretty(w.graph)
						w.add(spec)
						p.redraw()
						return
					}
				}
			})
		}
		if w.current != "" {
			button("移除节点及连线", func() {
				if syncDraft() {
					w.undoSnapshot = pretty(w.graph)
					w.remove(w.current)
					p.redraw()
				}
			})
			if len(ids) > 0 {
				ui.SelectNamed(w.target, append([]string{""}, ids...), func(id string) string { return names[id] }).Label("目标节点").Style(s.Width(152))
				ui.TextInput(w.sourcePort).Label("出口").Placeholder("出口").Style(s.Width(78))
				ui.TextInput(w.targetPort).Label("入口").Placeholder("入口").Style(s.Width(78))
				button("连接", func() {
					if !syncDraft() {
						return
					}
					w.undoSnapshot = pretty(w.graph)
					if err := w.connect(w.current, w.target.Peek(), w.sourcePort.Peek(), w.targetPort.Peek()); err != nil {
						p.alert(err.Error())
						return
					}
					p.redraw()
				})
			}
		}
	})
	bar(func() {
		if w.undoSnapshot != "" {
			button("撤销上次结构修改", func() {
				if v, err := jsonValue([]byte(w.undoSnapshot)); err == nil {
					w.graph = object(v)
					w.undoSnapshot = ""
					w.selectNode("")
					p.redraw()
				}
			})
		}
		if w.current != "" {
			ui.Text("节点名称").Style(muted)
			ui.TextInput(w.nodeName).Label("节点名称").Style(s.Width(166))
			button("应用属性", func() {
				if syncDraft() {
					p.redraw()
				}
			})
			ui.Text("拖动节点可调整位置").Style(muted)
		}
	})
	p.canvas(w, syncDraft)
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Gap(8)).Children(func() {
		if w.current == "" {
			ui.Text("选择节点编辑属性或添加连线").Style(muted)
			return
		}
		caption(nodeTitle(w.node(w.current)) + " · 节点属性")
		for i, edge := range rows(w.graph["edges"]) {
			if str(edge["sourceNodeID"]) != w.current {
				continue
			}
			bar(func() {
				ui.Text(first(edge, "sourcePortID") + "  →  " + names[str(edge["targetNodeID"])] + "  " + str(edge["targetPortID"]))
				button("断开", func() {
					if !syncDraft() {
						return
					}
					w.undoSnapshot = pretty(w.graph)
					a := w.graph["edges"].([]any)
					w.graph["edges"] = slices.Delete(a, i, i+1)
					p.redraw()
				})
			})
		}
		ui.TextArea(w.property).Label("节点属性").Style(s.Width(s.Fill), s.Height(250))
	})
}
func nodeTitle(n row) string {
	if t := str(object(n["data"])["title"]); t != "" {
		return t
	}
	return first(n, "type", "id")
}
func pos(n row) (float32, float32) {
	coords := object(object(n["meta"])["position"])
	get := func(k string) float32 {
		v, err := strconv.ParseFloat(str(coords[k]), 32)
		if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
			return 0
		}
		return float32(v)
	}
	return get("x"), get("y")
}
func (p *Panel) canvas(w *workflow, syncDraft func() bool) {
	nodes, edges := rows(w.graph["nodes"]), rows(w.graph["edges"])
	minX, minY, maxY := float32(0), float32(0), float32(0)
	for _, n := range nodes {
		x, y := pos(n)
		minX = min(x, minX)
		minY = min(y, minY)
		maxY = max(y, maxY)
	}
	scale := min(float32(.78), float32(154)/(maxY-minY+1))
	type point struct{ x, y float32 }
	points := map[string]point{}
	width := float32(560)
	for _, n := range nodes {
		x, y := pos(n)
		pt := point{min((x-minX)*.7, 12000) + 15, (y-minY)*scale + 16}
		width = max(width, pt.x+175)
		points[str(n["id"])] = pt
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(228), s.Overflow(s.ScrollX), s.Background(s.Palette.Surface), s.Radius(8)).Children(func() {
		ui.Box().Style(s.Width(width), s.Height(220)).Draw(func(paint *ui.Painter, r ui.Rect) {
			for _, edge := range edges {
				a, ok := points[str(edge["sourceNodeID"])]
				if !ok {
					continue
				}
				b, ok := points[str(edge["targetNodeID"])]
				if !ok {
					continue
				}
				x, y := r.X+b.x, r.Y+b.y+19
				paint.Line(r.X+a.x+132, r.Y+a.y+19, x, y, 1.6, accent)
				paint.Line(x-6, y-4, x, y, 1.6, accent)
				paint.Line(x-6, y+4, x, y, 1.6, accent)
			}
		}).Children(func() {
			for _, n := range nodes {
				id := str(n["id"])
				pt := points[id]
				label := truncate(nodeTitle(n), 13)
				selectFn := func() {
					if syncDraft() {
						w.selectNode(id)
						p.redraw()
					}
				}
				var el ui.Element
				if id == w.current {
					el = primary(label, selectFn)
				} else {
					el = button(label, selectFn)
				}
				el.Style(s.Position(s.Absolute), s.Left(pt.x), s.Top(pt.y), s.Width(132), s.Height(38), s.Overflow(s.Clip), s.SingleLine(true))
				var sx, sy float32
				var held bool
				el.OnPointer(func(ev ui.PointerEvent) {
					switch ev.Kind {
					case ui.PointerPress:
						sx, sy = ev.X, ev.Y
						held = true
					case ui.PointerCancel:
						held = false
					case ui.PointerRelease:
						if !held {
							return
						}
						held = false
						dx, dy := ev.X-sx, ev.Y-sy
						if dx*dx+dy*dy < 25 || !syncDraft() {
							return
						}
						w.undoSnapshot = pretty(w.graph)
						node := w.node(id)
						if node == nil {
							return
						}
						x, y := pos(node)
						if object(node["meta"]) == nil {
							node["meta"] = row{}
						}
						meta := object(node["meta"])
						if object(meta["position"]) == nil {
							meta["position"] = row{}
						}
						position := object(meta["position"])
						position["x"] = x + dx/.7
						position["y"] = y + dy/max(.15, scale)
						w.selectNode(id)
						p.redraw()
					}
				})
			}
		})
	})
}
func (p *Panel) workflowTemplates() {
	p.fetch("GET", root+"ai-workflow/template/list", nil, func(v any) {
		templates := rows(v)
		if len(templates) == 0 {
			p.alert("暂无模板")
			return
		}
		options := make([]string, 0, len(templates))
		for _, t := range templates {
			options = append(options, str(t["code"])+"="+str(t["name"]))
		}
		p.edit("使用模板", "", "aiAgent.create", fields(f("template", "模板", strings.Join(options, "|"), str(templates[0]["code"]))), nil, nil)
		p.editor.custom = func(body row) {
			for _, t := range templates {
				if t["code"] == body["template"] {
					p.workflowForm(t, row{}, "create")
					return
				}
			}
		}
	})
}
func (p *Panel) workflowActions(r row) {
	id := number(r["id"])
	key := row{"workflowId": id}
	p.action("使用情况", "aiAgent.view", func() { p.inspect("使用情况", "ai-workflow/"+str(id)+"/usage") })
	p.action("版本", "aiAgent.view", func() { p.inspect("版本历史", "ai-workflow/version/list"+qid("workflowId", id)) })
	p.action("还原", "aiAgent.update", func() {
		p.edit("还原工作流版本", "ai-workflow/restore-version", "aiAgent.update", fields(f("workflowVersionId", "版本编号", "!id")), nil, key)
	})
	if object(r["draftDefinition"]) != nil {
		p.action("发布草稿", "aiAgent.update", func() {
			p.write("ai-workflow/validate", "aiAgent.update", row{"definition": r["draftDefinition"]}, func(v any) {
				if object(v)["valid"] != true {
					p.show("校验未通过", v)
					return
				}
				p.confirm(fmt.Sprintf("发布工作流 #%d", id), "ai-workflow/publish", "aiAgent.update", row{"workflowId": id, "definition": r["draftDefinition"]})
			})
		})
	}
}
