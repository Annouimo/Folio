package ui

// 沿用 ArcMD 正文留白和圆角，顶栏与侧栏同底色。单行顶栏去掉前进、后退按钮。字数放正文右下。
// 无多标签页、常驻格式工具栏或反向链接区。左右滑动切换工作区并恢复现场。
//
// 应用运行时默认注册系统级 ⌘J，可改键或关闭。冲突时提示并保留应用内入口。
// 从其他应用或工作区唤起 Folio，进入日记工作区，按当前本地日期定位月历与正文，
// 聚焦编辑器。已打开今天时复用现场。未配置日记目录时引导选择。

import (
	"github.com/Annouimo/Folio/journal"
	"github.com/Annouimo/Folio/markdown"

	s "github.com/egoist/mygo/style"
	u "github.com/egoist/mygo/ui"
	"math"
	"path/filepath"

	"time"
)

func label(text string, size float32, c s.Color) {
	u.Text(text).Style(s.FontSize(size), s.TextColor(c), s.SingleLine(true), s.MinWidth(0))
}
func (a *App) button(name string, click func(), strong bool) {
	p := a.p
	c := p.muted
	weight := 400
	if strong {
		c = p.ink
		weight = 600
	}
	u.Row().Label(name).Style(s.Height(31), s.Padding(0, 9), s.Radius(7), s.Align(s.Center), s.Hover(s.Background(p.accent.Alpha(.12)))).OnClick(click).Children(func() {
		u.Text(name).Style(s.SingleLine(true), s.MinWidth(0), s.FontSize(14), s.FontWeight(weight), s.TextColor(c))
	})
}
func (a *App) show(panel string) {
	if !a.available() {
		return
	}
	a.opening++
	a.panel = panel
	a.field = u.NewSignal("")
	if panel == "settings" {
		a.field.Set(a.Writing.Font)
	}
	if panel == "key" {
		a.field.Set(a.Hotkey)
	}
	if panel == "" && a.doc() != nil {
		a.doc().Editor.Focus()
	}
	a.redraw()
}
func (a *App) history(back bool) {
	if w := a.space(); w != nil {
		if back && len(w.Back) > 0 {
			a.open(w.Back[len(w.Back)-1], false, -1)
		} else if !back && len(w.Forward) > 0 {
			a.open(w.Forward[len(w.Forward)-1], false, 2)
		}
	}
}
// 待调整：参考 ArcMD b0e9c68 internal/app/spaceswitch.go，替换累计阈值后瞬切。
// 侧栏内双指横滑时，工作区标题与日历或文件树整页跟手。固定顶栏框架，
// 不拖动整篇正文。手势开始先判方向，保留纵向滚动及正文横向操作。
// 松手结合末段速度和位移决定翻一页或回原位，沿用释放速度平滑收敛，
// 首尾有阻尼，忽略惯性重复翻页。取消不改变活动文档。确认后同步标题与编辑现场。
// 保护输入法组合、待保存内容、选区和撤销历史。支持减少动态效果。
// 验证快扫、慢拖、反向取消、跨工作区返回、⌘J 与单工作区边界。
func (a *App) swipeSpace(e u.ScrollEvent) bool {
	if len(a.Spaces) < 2 || !e.Precise || e.Momentum || math.Abs(float64(e.DX)) <= math.Abs(float64(e.DY))*2 {
		return false
	}
	if time.Since(a.lastSwipe) > 300*time.Millisecond {
		a.swipe = 0
	}
	a.lastSwipe = time.Now()
	if math.Abs(float64(a.swipe)) < 80 {
		a.swipe += e.DX
		if a.swipe >= 80 {
			a.activate(a.Active + 1)
		} else if a.swipe <= -80 {
			a.activate(a.Active - 1)
		}
	}
	return true
}
// 待调整：日记顶栏仅显示日期与星期，省去重复的 Journal；普通文档保留路径。
// 顶栏约 46 pt，按系统窗口控制区与实际侧栏宽度布局。panel-left 靠侧栏右缘，
// 折叠后避开系统按钮。标题从正文卡片左缘内缩约 16 pt，星期或父路径用次要色。
// 保留空白拖窗区域。右侧仅 cloud-upload、ellipsis，短暂状态不挤动标题。
// 外围按钮统一使用 Lucide SVG，参考 ArcMD internal/app/icons.go 并保留许可。
// 图标约 17–18 pt，点击区 30–32 pt，悬停轻微高亮。提交按钮的悬停提示和
// 辅助功能名称均为“提交并推送”。点击仍打开提交确认面板，不直接推送。
// 右上角更多使用锚定按钮的紧凑弹出菜单，保留正文现场，Esc 或点外部收起并恢复焦点。
func (a *App) View() {
	c := u.Current()
	u.Shortcut(u.Cmd, u.KeyJ, a.today)
	u.Shortcut(u.Cmd, u.KeyS, func() { a.save(a.doc(), nil) })
	u.Shortcut(u.Cmd, u.KeyN, func() {
		if a.space() != nil && !a.space().Journal {
			a.show("new")
		}
	})
	u.Shortcut(u.Cmd, u.KeyW, func() {
		if a.Window != nil {
			a.remember()
			a.Window.Hide()
		}
	})
	u.Shortcut(0, u.KeyEscape, func() {
		if a.panel != "" {
			a.show("")
		}
	})
	type layout struct {
		rev           int
		width, height float32
		dark          bool
	}
	u.DynamicOn(func() layout { z := c.Size().Get(); return layout{a.tick.Get(), z.Width, z.Height, c.Theme().Dark} }, func(l layout) {
		dark := a.Appearance == 2 || a.Appearance == 0 && l.dark
		a.height = l.height
		a.p = colors(dark)
		a.theme = theme(dark)
		p := a.p
		w := a.space()
		d := a.doc()
		u.Themed(a.theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.bar)).OnScroll(a.swipeSpace).Children(func() {
			u.Row().Style(s.Height(54), s.Align(s.Center), s.Padding(0, 14, 0, 84), s.NoShrink(true)).Children(func() {
				if w != nil {
					a.button("◫", func() {
						if a.available() {
							a.hidden = !a.hidden
							a.redraw()
						}
					}, true)
					a.button("〈", func() { a.history(true) }, false)
					a.button("〉", func() { a.history(false) }, false)
				}
				title := "Folio"
				if w != nil {
					title = filepath.Base(w.Root)
					if w.Path != "" {
						path := w.Path
						if date, ok := journal.Parse(path); ok && w.Journal {
							path = date.Format("2006 年 1 月 2 日")
						}
						title += "   /   " + path
					}
				}
				u.Row().DragWindow().Style(s.Grow(1), s.MinWidth(0), s.Height(50), s.Align(s.Center), s.PaddingLeft(16)).Children(func() { label(title, 14, p.ink) })
				if w != nil {
					u.DynamicOn(a.status.Get, func(v string) {
						if v != "" {
							label(v, 12, p.accent)
						}
					})
					a.button("提交并推送", a.inspect, false)
				}
				a.button("•••", func() { a.show("menu") }, true)
			})
			u.DynamicOn(a.notice.Get, func(msg string) {
				if msg != "" {
					u.Row().Style(s.Padding(5, 16), s.Align(s.Center), s.Gap(8)).Children(func() {
						u.Text(msg).Style(s.TextColor(p.accent), s.FontSize(13), s.Grow(1), s.MinWidth(0))
						a.button("关闭", func() { a.notice.Set("") }, false)
					})
				}
			})
			u.Row().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 10, 10, 0)).Children(func() {
				width := l.width - 10
				if w != nil && !a.hidden {
					a.side()
					width -= rail
				} else {
					u.Box().Style(s.Width(10))
					width -= 10
				}
				u.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Radius(15), s.Background(p.paper), s.Overflow(s.Clip)).Children(func() {
					if a.panel != "" {
						a.controls()
						return
					}
					if d == nil {
						a.empty()
						return
					}
					d.Editor.View(markdown.Options{Width: width, Theme: a.theme, Preferences: a.Writing, Changed: func() { a.change(d) }, LoadPreview: a.preview(d), Attach: func() { a.attach(d) }, Link: a.follow})
				})
			})
		})
	})
}
func (a *App) empty() {
	u.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(16)).Children(func() {
		if a.space() == nil {
			label("Folio", 36, a.p.accent)
			label("选择一个本地文件夹，开始写作", 16, a.p.muted)
			a.button("添加日记工作区", func() { a.choose(true) }, true)
			a.button("添加普通工作区", func() { a.choose(false) }, false)
		} else {
			label("选择一篇 Markdown 文档", 18, a.p.muted)
			if !a.space().Journal {
				a.button("新建文档   ⌘N", func() { a.show("new") }, true)
			} else {
				a.button("打开今天   ⌘J", a.today, true)
			}
		}
	})
}
