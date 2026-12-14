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
	"github.com/egoist/mygo"

	s "github.com/egoist/mygo/style"
	u "github.com/egoist/mygo/ui"

	"path/filepath"
	"strings"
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
	a.stopPaging()
	a.opening++
	a.panel = panel
	if panel == "git" {
		a.gitError = ""
		a.gitScroll = u.NewScrollState()
	}
	a.field = u.NewSignal("")
	if panel == "settings" {
		a.settingsScroll = u.NewScrollState()
	}
	if panel == "" && a.doc() != nil {
		a.doc().Editor.Focus()
	}
	a.redraw()
}

// 普通工作区仅显示相对父路径和文件名，不拼接根目录名。
// 根文件略去点号和分隔符。空间不足先缩短父路径，保留文件名。
// 日记顶栏仅显示日期与星期，省去重复的 Journal；普通文档保留路径。
// 顶栏约 46 pt，按系统窗口控制区与实际侧栏宽度布局。panel-left 靠侧栏右缘，
// 折叠后避开系统按钮。标题从正文卡片左缘内缩约 16 pt，星期或父路径用次要色。
// 保留空白拖窗区域。右侧仅 cloud-upload、ellipsis，短暂状态不挤动标题。
// 外围按钮统一使用 Lucide SVG，参考 ArcMD internal/app/icons.go 并保留许可。
// 图标约 17–18 pt，点击区 30–32 pt，悬停轻微高亮。提交按钮的悬停提示和
// 辅助功能名称均为“提交并推送”。点击仍打开提交确认面板，不直接推送。
// 右上角更多使用锚定按钮的紧凑弹出菜单，保留正文现场，Esc 或点外部收起并恢复焦点。
func (a *App) View() {
	c := u.Current()
	u.Watch(a.success.Get, func(msg, prev string) {
		if msg != "" {
			u.OnCleanup(c.After(3*time.Second, func() { a.success.Set("") }))
		}
	})
	u.Shortcut(u.Cmd, u.KeyJ, a.today)
	u.Shortcut(u.Cmd, u.KeyComma, a.SettingsPanel)
	u.Shortcut(u.Cmd, u.KeyS, func() { a.save(a.doc(), nil) })
	u.Shortcut(u.Cmd, u.KeyN, func() {
		if a.space() != nil && !a.space().Journal {
			a.show("new")
		}
	})
	u.Shortcut(u.Cmd, u.KeyQ, mygo.App.Quit)
	u.Shortcut(u.Cmd, u.KeyW, func() {
		if a.Window != nil {
			a.Window.Close()
		}
	})
	type layout struct {
		rev           int
		width, height float32
		dark          bool
	}
	u.DynamicOn(func() layout { z := c.Size().Get(); return layout{a.tick.Get(), z.Width, z.Height, c.Theme().Dark} }, func(l layout) {
		if t := a.pager.turn; t != nil && t.ready {
			t.ready = false
			t.start = c.Now()
			c.After(0, func() { a.animate(c) })
		}
		dark := a.Appearance == 2 || a.Appearance == 0 && l.dark
		a.height = l.height
		if a.pendingAnchor && a.height > 0 {
			a.anchor(a.month)
		}
		a.p = colors(dark)
		a.theme = theme(dark)
		p := a.p
		w := a.space()
		d := a.doc()
		// 只更新裁剪宽度，保持编辑器和月历在过渡过程中挂载。
		expanded := u.NewSignal(w != nil && !a.hidden)
		dock := u.AnimateTo(func() float32 {
			if expanded.Get() {
				return rail
			}
			return 10
		}, u.Animation{Duration: 190 * time.Millisecond, Ease: u.EaseOut})
		u.Themed(a.theme).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.bar)).Children(func() {
			u.Row().Style(s.Height(46), s.Align(s.Center), s.Padding(0, 12, 0, 0), s.NoShrink(true)).Children(func() {
				u.Row().DragWindow().Style(s.Width(func() float32 { return max(128, dock.Get()) - 44 }), s.Height(46))
				if w != nil {
					a.icon("切换侧栏", iconSidebar, func() {
						if a.available() {
							a.hidden = !a.hidden
							expanded.Set(!a.hidden)
						}
					})
				} else {
					u.Box().Style(s.Width(32))
				}
				u.Row().DragWindow().Style(s.Grow(1), s.MinWidth(0), s.Height(46), s.Align(s.Center), s.PaddingLeft(28), s.Gap(14), s.Overflow(s.Clip)).Children(func() {
					if w == nil {
						label("Folio", 15, p.ink)
						return
					}
					if date, ok := journal.Parse(w.Path); ok && w.Journal {
						label(date.Format("2006 年 1 月 2 日"), 15, p.ink)
						label("星期"+string([]rune("日一二三四五六")[date.Weekday()]), 14, p.muted)
					} else if w.Path != "" {
						if parent := parentPath(w.Path); parent != "" {
							u.Row().Style(s.MinWidth(0), s.Overflow(s.Clip), s.Justify(s.End)).Children(func() {
								u.Text(parent+" /").Style(s.SingleLine(true), s.NoShrink(true), s.FontSize(14), s.TextColor(p.muted))
							})
						}
						u.Text(filepath.Base(w.Path)).Style(s.NoShrink(true), s.SingleLine(true), s.FontSize(15), s.TextColor(p.ink))
					}
				})
				if w != nil {
					a.icon("提交并推送", iconUpload, a.inspect)
				}
				a.icon("更多", iconEllipsis, nil)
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
				width := l.width - 20
				if w != nil && !a.hidden {
					width = l.width - 10 - rail
				}
				u.Column().Style(s.Width(dock.Get), s.NoShrink(true), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
					if w != nil {
						u.Show(func() bool { return dock.Get() > 10 }, func() { u.Column().Style(s.Width(rail), s.Height(s.Fill)).Children(a.strip) })
					}
				})
				u.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Radius(15), s.Background(p.paper), s.Overflow(s.Clip)).Children(func() {
					if d == nil {
						a.empty()
						return
					}
					d.Editor.View(markdown.Options{Width: width, Theme: a.theme, Preferences: a.Writing,
						Changed: func() { a.change(d) }, LoadPreview: a.preview(d), Link: a.follow,
						BodyTransform: func() (float32, float32) {
							progress := a.bodyShift.Get()
							return 10 * progress, 1 - .78*abs32(progress)
						}})
					u.DynamicOn(a.success.Get, func(v string) {
						if v != "" {
							u.Row().Style(s.Position(s.Absolute), s.Bottom(24), s.Right(32), s.Background(p.bar), s.Radius(9), s.Padding(9, 15)).Children(func() { label(v, 13, p.ink) })
						}
					})
					u.DynamicOn(a.status.Get, func(v string) {
						if v != "" {
							u.Row().Style(s.Position(s.Absolute), s.Bottom(12), s.Left(14)).Children(func() { label(v, 11, p.muted) })
						}
					})
				})
			})
			if a.panel != "" {
				open := u.NewSignal(true)
				u.Watch(open.Get, func(v, prev bool) {
					if !v {
						if a.busy {
							open.Set(true)
							return
						}
						a.show("")
					}
				})
				u.DialogBase(open, func(back, panel u.Element) {
					back.Style(s.Background(s.RGBA(0, 0, 0, .26)))
					h := float32(226)
					width := float32(448)
					if a.panel == "settings" {
						h = 666
						width = 584
					} else if a.panel == "git" {
						h = 480
						width = 548
					}
					panel.Style(s.Width(width), s.Height(min(h, l.height-56)), s.Background(p.paper), s.Radius(16), s.Overflow(s.Clip)).Children(a.controls)
				})
			}
		})
	})
}
func (a *App) icon(name string, glyph *u.SVG, click func()) {
	a.iconState(name, glyph, click, false)
}
func (a *App) iconState(name string, glyph *u.SVG, click func(), disabled bool) {
	b := u.ButtonBase().Disabled(disabled).KeepFocus().Label(name).Style(s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center), s.Radius(7), s.Hover(s.Background(a.p.accent.Alpha(.12))))
	if name != "关闭" {
		b.Tooltip(name)
	}
	if click != nil {
		b.OnClick(click)
	} else {
		b.PopoverMenuButton(a.more, u.PopoverMenuButtonOptions{Placement: u.Placement{Align: s.End}})
	}
	b.Children(func() { u.Icon(glyph).Style(s.FontSize(18), s.TextColor(a.p.ink)) })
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
				a.button("新建文档   "+commandKey("N"), func() { a.show("new") }, true)
			} else {
				a.button("打开今天   "+commandKey("J"), a.today, true)
			}
		}
	})
}

func parentPath(path string) string {
	dir := filepath.Dir(path)
	if dir == "." {
		return ""
	}
	return strings.ReplaceAll(filepath.ToSlash(dir), "/", " / ")
}
