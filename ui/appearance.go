package ui

// 使用 design.md 第 7 节的固定色表。应用统一解析系统、浅色或深色设置，
// 向窗口和独立编辑器传递同一套颜色。跟随系统时同步刷新已打开的工作区。
// 选中日期用强调色圆底配顶栏底色数字。今天未选中时仅突出字色。
// 次要日期直接使用次要文字色，避免叠加透明度后难以阅读。
// 验证两种外观下的日期、正文选区、链接、代码高亮、公式和专注模式。

import (
	s "github.com/egoist/mygo/style"
	u "github.com/egoist/mygo/ui"
)

type palette struct{ bar, paper, ink, accent, muted s.Color }

func colors(dark bool) palette {
	if dark {
		return palette{s.Hex("#24201D"), s.Hex("#302B27"), s.Hex("#EEE5D8"), s.Hex("#E1B887"), s.Hex("#B8AA99")}
	}
	return palette{s.Hex("#EDE2D0"), s.Hex("#FBF6EB"), s.Hex("#392F26"), s.Hex("#805538"), s.Hex("#705F50")}
}
func theme(dark bool) *u.Theme {
	t := u.LightTheme()
	if dark {
		t = u.DarkTheme()
	}
	p := colors(dark)
	t = t.WithAccent(p.accent)
	t.Text = p.ink
	t.TextMuted = p.muted
	t.Background = p.paper
	t.Surface = p.paper
	t.Selection = p.accent.Alpha(.26)
	t.AccentText = p.bar
	return t
}
