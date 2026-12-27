//go:build windows || (darwin && !ios)

package admin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type row = map[string]any

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	switch v.(type) {
	case row, []any, []int64, []string:
		b, _ := json.Marshal(v)
		return string(b)
	}
	return fmt.Sprint(v)
}
func number(v any) int64 { x, _ := strconv.ParseInt(str(v), 10, 64); return x }
func object(v any) row   { r, _ := v.(row); return r }
func rows(v any) []row {
	var result []row
	if values, ok := v.([]any); ok {
		for _, item := range values {
			if r := object(item); r != nil {
				result = append(result, r)
			}
		}
	}
	return result
}
func jsonValue(raw []byte) (any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if !json.Valid(raw) {
		return nil, errors.New("请输入有效的 JSON")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	err := d.Decode(&v)
	return v, err
}
func pretty(v any) string { b, _ := json.MarshalIndent(v, "", "  "); return string(b) }
func first(r row, keys ...string) string {
	for _, k := range keys {
		if v := str(r[k]); v != "" {
			return v
		}
	}
	return ""
}
func title(r row) string {
	if v := first(r, "title", "name", "displayName", "nickname", "customerName", "username", "question", "ticketNo", "agentName", "workflowName", "code", "contactValue", "text", "message", "content", "id"); v != "" {
		return truncate(v, 52)
	}
	return "—"
}
func truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

const root = "/api/dashboard/"
const perPage = 20

// The schema is an allow-list. Only declared editable fields may be posted,
// independent of how many audit or derived fields the server returns.
type field struct {
	key, label, kind, initial string
	required                  bool
}

func f(key, label string, opts ...string) field {
	x := field{key: key, label: label}
	if len(opts) > 0 {
		x.kind = opts[0]
	}
	if len(opts) > 1 {
		x.initial = opts[1]
	}
	if strings.HasPrefix(x.kind, "!") {
		x.required = true
		x.kind = x.kind[1:]
	}
	return x
}
func fields(items ...field) []field { return items }
func (x field) options() ([]string, map[string]string) {
	var keys []string
	names := map[string]string{}
	for item := range strings.SplitSeq(x.kind, "|") {
		if k, v, ok := strings.Cut(item, "="); ok {
			keys = append(keys, k)
			names[k] = v
		}
	}
	return keys, names
}
func (x field) initialText(r row) string {
	v, ok := r[x.key]
	if !ok || v == nil {
		return x.initial
	}
	if x.kind == "secret" {
		return ""
	}
	switch x.kind {
	case "json", "array":
		return pretty(v)
	case "config":
		if obj, err := jsonValue([]byte(str(v))); err == nil && obj != nil {
			return pretty(obj)
		}
	case "ids", "lines":
		if a, ok := v.([]any); ok {
			parts := make([]string, 0, len(a))
			for _, i := range a {
				if m := object(i); m != nil {
					i = m["id"]
				}
				parts = append(parts, str(i))
			}
			if x.kind == "lines" {
				return strings.Join(parts, "\n")
			}
			return strings.Join(parts, ", ")
		}
	}
	return str(v)
}
func (x field) parse(s string) (any, error) {
	s = strings.TrimSpace(s)
	if s == "" && x.required {
		return nil, fmt.Errorf("请填写%s", x.label)
	}
	err := fmt.Errorf("请检查%s", x.label)
	if keys, _ := x.options(); len(keys) > 0 {
		if !slices.Contains(keys, s) {
			return nil, err
		}
		if i, e := strconv.Atoi(s); e == nil {
			return i, nil
		}
		return s, nil
	}
	switch x.kind {
	case "num", "id":
		if s == "" {
			return 0, nil
		}
		i, e := strconv.ParseInt(s, 10, 64)
		if e != nil || i < 0 || x.required && x.kind == "id" && i == 0 {
			return nil, err
		}
		return i, nil
	case "float":
		if s == "" {
			return 0, nil
		}
		v, e := strconv.ParseFloat(s, 64)
		if e != nil || v < 0 || v > 1 || v != v {
			return nil, err
		}
		return v, nil
	case "ids", "weekdays":
		ids := []int64{}
		for _, part := range strings.FieldsFunc(s, func(c rune) bool { return strings.ContainsRune(",， 、\t\n", c) }) {
			id, e := strconv.ParseInt(part, 10, 64)
			if e != nil || id < 0 || x.kind == "ids" && id == 0 || x.kind == "weekdays" && (id < 1 || id > 7) {
				return nil, err
			}
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		if x.required && len(ids) == 0 {
			return nil, err
		}
		return ids, nil
	case "lines":
		a := []string{}
		for line := range strings.SplitSeq(s, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				a = append(a, line)
			}
		}
		return a, nil
	case "bool":
		return s == "true", nil
	case "array", "json", "config":
		if s == "" {
			if x.kind == "array" {
				return []any{}, nil
			}
			if x.kind == "config" {
				return "{}", nil
			}
			return row{}, nil
		}
		v, e := jsonValue([]byte(s))
		if e != nil {
			return nil, fmt.Errorf("%s格式错误，请检查 JSON", x.label)
		}
		if x.kind == "array" {
			if _, ok := v.([]any); !ok {
				return nil, err
			}
		} else if object(v) == nil {
			return nil, err
		}
		if x.kind == "config" {
			return str(v), nil
		}
		return v, nil
	case "clock", "date":
		layout := "15:04"
		if x.kind == "date" {
			layout = "2006-01-02"
		}
		if _, e := time.Parse(layout, s); e != nil {
			return nil, err
		}
	}
	return s, nil
}

type resource struct {
	path, label, perm           string
	columns, form, filters      []field
	status, sort, del, noDetail bool
}

func (d resource) allowed(action string) string {
	if d.path == "customer-contact" && action != "view" {
		return "customer.update"
	}
	if d.perm == "" || d.perm == "admin" {
		return d.perm
	}
	return d.perm + "." + action
}
func (d resource) listRequest(page int, filters row) (string, string, any) {
	params := maps.Clone(filters)
	if params == nil {
		params = row{}
	}
	params["limit"] = perPage
	params["page"] = page
	suffix := "/list"
	switch d.path {
	case "customer":
		return "POST", root + "customer/list", params
	case "dashboard":
		suffix = "/overview"
	case "reception/policy", "reception/report":
		suffix = ""
	case "mcp":
		suffix = "/list_servers"
	case "knowledge-directory":
		suffix = "/list_all"
	case "ticket/view":
		suffix = "_list"

	}
	q := url.Values{}
	for k, v := range params {
		if str(v) != "" {
			q.Set(k, str(v))
		}
	}
	return "GET", root + d.path + suffix + "?" + q.Encode(), nil
}
func unpack(v any) ([]row, int) {
	m := object(v)
	if m == nil {
		list := rows(v)
		return list, len(list)
	}
	for _, key := range []string{"results", "rows", "servers", "items", "data"} {
		if v, found := m[key]; found && v == nil && (key == "results" || key == "rows") {
			return nil, int(number(object(m["page"])["total"]))
		}
		if a, ok := m[key].([]any); ok {
			total := int(number(object(m["page"])["total"]))
			if total == 0 {
				total = int(number(m["total"]))
			}
			return rows(a), max(total, len(a))
		}
	}
	return []row{m}, 1
}
func idList(v any) []int64 {
	out := []int64{}
	for _, r := range rows(v) {
		if i := number(r["id"]); i > 0 {
			out = append(out, i)
		}
	}
	return out
}
