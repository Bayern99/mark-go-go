package portraitgallery

import (
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/egoist/mygo/ui"
)

const (
	Toast        Component = "Toast"
	ToastSuccess Component = "ToastSuccess"
	ToastInfo    Component = "ToastInfo"
	ToastWarning Component = "ToastWarning"
	ToastDanger  Component = "ToastDanger"
)

func init() {
	for _, d := range []struct {
		name             Component
		label, longLabel string
	}{
		{Toast, "Status", "当前操作状态已更新"},
		{ToastSuccess, "Saved", "文档已成功保存"},
		{ToastInfo, "Generating…", "正在生成文档视图"},
		{ToastWarning, "Check this file", "磁盘上的文件已经发生变化"},
		{ToastDanger, "Something went wrong", "操作失败，请检查错误详情"},
	} {
		register(Definition{Name: d.name, Role: ui.RoleStatus, Label: d.label, LongLabel: d.longLabel, build: toastCell})
	}
}

func toastCell(cell Cell) ui.Element {
	el := portrait.Toast(portrait.ToastSpec{
		ID:    "gallery:" + string(cell.Component),
		Tone:  toastTone(portrait.Resolve(portrait.DefaultSpace, false), cell.Component),
		Title: labelFor(cell),
	})
	if cell.State == FocusVisible {
		el.Focusable()
	}
	return controlState(el, cell)
}

func toastTone(tok *portrait.Tokens, component Component) portrait.Tone {
	switch component {
	case ToastSuccess:
		return tok.Tones.Success
	case ToastInfo:
		return tok.Tones.Info
	case ToastWarning:
		return tok.Tones.Warning
	case ToastDanger:
		return tok.Tones.Danger
	default:
		return tok.Tones.Neutral
	}
}
