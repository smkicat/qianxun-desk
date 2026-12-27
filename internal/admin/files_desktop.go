//go:build windows || (darwin && !ios)

package admin

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

func (p *Panel) saveFile(name string, load func(context.Context) ([]byte, error)) {
	p.execute(true, func(ctx context.Context) (any, error) {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "保存文件", DefaultPath: name})
		if err != nil || path == "" {
			return false, err
		}
		data, err := load(ctx)
		if err != nil {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if len(data) == 0 {
			return nil, errors.New("没有可导出的内容")
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			return nil, errors.New("保存失败，请选择有写入权限的文件夹")
		}
		return true, nil
	}, func(v any) {
		if v == true {
			p.alert("文件已保存")
		}
	})
}
func (p *Panel) download(path, name string) {
	p.saveFile(name, func(ctx context.Context) ([]byte, error) { return p.c.Download(ctx, root+path) })
}
func (p *Panel) exportReport() {
	var buf bytes.Buffer
	buf.WriteString("\uFEFF")
	w := csv.NewWriter(&buf)
	header := []string{"用户编号"}
	for _, x := range p.d.columns {
		if x.key == "firstReplySeconds" {
			header = append(header, "平均首响（秒）")
			continue
		}
		header = append(header, x.label)
	}
	if err := w.Write(header); err != nil {
		p.alert(err.Error())
		return
	}
	for _, item := range p.list {
		line := []string{str(number(item["userId"]))}
		for _, x := range p.d.columns {
			value := str(item[x.key])
			if t := strings.TrimSpace(value); len(t) > 0 && strings.ContainsAny(t[:1], "=+-@") {
				value = "'" + value
			}
			line = append(line, value)
		}
		if err := w.Write(line); err != nil {
			p.alert(err.Error())
			return
		}
	}
	w.Flush()
	if w.Error() != nil {
		p.alert("生成报表失败")
		return
	}
	p.saveFile("接待报表.csv", func(context.Context) ([]byte, error) { return buf.Bytes(), nil })
}
func (p *Panel) importFAQ() {
	const perm = "knowledgeFAQ.create"
	options := "append=追加"
	if p.can("knowledgeFAQ.update") {
		options += "|overwrite=覆盖已有问答"
	}
	p.edit("导入问答", "knowledge-faq/import", perm, fields(f("mode", "导入方式", options, "append")), nil, row{"knowledgeBaseId": p.scope["knowledgeBaseId"]})
	e := p.editor
	e.custom = func(body row) {
		if body["mode"] == "overwrite" && !p.can("knowledgeFAQ.update") {
			p.alert("没有覆盖问答的权限")
			return
		}
		if !e.review {
			e.review = true
			p.redraw()
			return
		}
		p.execute(true, func(ctx context.Context) (any, error) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择问答文件", Filters: []mygo.FileFilter{{Name: "Excel", Extensions: []string{"xlsx"}}}})
			if err != nil || len(paths) == 0 {
				return nil, err
			}
			if !strings.EqualFold(filepath.Ext(paths[0]), ".xlsx") {
				return nil, errors.New("请选择 Excel 工作簿")
			}
			file, err := os.Open(paths[0])
			if err != nil {
				return nil, errors.New("无法打开文件")
			}
			defer file.Close()
			const maxSize = 32 << 20
			data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
			if err != nil || len(data) == 0 || len(data) > maxSize {
				return nil, errors.New("文件不可读或超过 32 MB")
			}
			var result row
			err = p.c.Upload(ctx, root+e.path, map[string]string{"knowledgeBaseId": str(body["knowledgeBaseId"]), "mode": str(body["mode"])}, filepath.Base(paths[0]), data, &result)
			return result, err
		}, func(v any) {
			if v == nil {
				return
			}
			p.reload()
			p.show("导入结果", v)
		})
	}
}

func (p *Panel) uploadAvatar(e *editor) {
	p.execute(true, func(ctx context.Context) (any, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择头像", Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "webp"}}}})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		file, err := os.Open(paths[0])
		if err != nil {
			return nil, errors.New("无法打开图片")
		}
		defer file.Close()
		const limit = 8 << 20
		content, err := io.ReadAll(io.LimitReader(file, limit+1))
		if err != nil || len(content) == 0 || len(content) > limit {
			return nil, errors.New("请选择小于 8 MB 的图片")
		}
		var result row
		err = p.c.Upload(ctx, root+"asset/create", map[string]string{"prefix": "avatar"}, filepath.Base(paths[0]), content, &result)
		return result, err
	}, func(v any) {
		if v == nil {
			return
		}
		if id := first(object(v), "assetId", "url"); id != "" {
			e.signals["avatar"].Set(id)
			p.alert("已上传，请保存更改")
		} else {
			p.alert("服务未返回头像编号")
		}
	})
}
