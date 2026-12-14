package ui

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	u "github.com/egoist/mygo/ui"
	"path/filepath"
)

// 设置即时应用，滚动状态独立于正文。工作区排序跟踪对象，不按旧索引切换。
func (a *App) settings() {
	p := a.p
	apply := func() { a.remember(); a.redraw() }
	group := func(name string) {
		u.Row().Style(s.Height(42), s.PaddingTop(8), s.Align(s.Center)).Children(func() { u.Text(name).Style(s.FontSize(13), s.TextColor(p.accent), s.FontWeight(600)) })
	}
	row := func(name string, control func()) {
		u.Row().Style(s.Height(40), s.Align(s.Center), s.Gap(5)).Children(func() { label(name, 14, p.ink); u.Spacer(); control() })
	}
	toggle := func(name string, b *bool, invert bool) {
		row(name, func() {
			on := u.NewSignal(*b != invert)
			u.Switch(on, "").Label(name)
			u.Watch(on.Get, func(v, prev bool) {
				if *b == (v != invert) {
					return
				}
				*b = v != invert
				if b == &a.DisableHotkey {
					a.hotkey()
				}
				if b == &a.Manual && !a.Manual {
					for _, w := range a.Spaces {
						if w.Current != nil && w.Current.Dirty() {
							a.change(w.Current)
						}
					}
				}
				apply()
			})
		})
	}
	group("外观")
	row("主题", func() {
		u.Row().Style(s.Background(p.bar), s.Padding(3), s.Radius(9)).Children(func() {
			for i, n := range []string{"跟随系统", "浅色", "深色"} {
				b := u.Row().Style(s.Padding(6, 14), s.Radius(7)).Label(n).OnClick(func() { a.Appearance = i; apply() })
				if a.Appearance == i {
					b.Style(s.Background(p.paper))
				}
				b.Children(func() { label(n, 13, p.ink) })
			}
		})
	})
	o := &a.Writing
	row("正文字体", func() {
		name := o.Font
		if name == "" {
			name = "默认字体"
		}
		u.ButtonBase().Label("选择字体").PopoverMenuButton(func(m *u.Menu) {
			m.Item("默认字体").OnClick(func() { o.Font = ""; apply() })
			for _, font := range u.FontFamilies() {
				n := font.Name
				m.Item(n).Content(func(_ u.MenuItemContent) { u.Text(n).Style(s.Font(n), s.FontSize(15), s.TextColor(p.ink)) }).OnClick(func() { o.Font = n; apply() })
			}
		}).Style(s.Height(32), s.MaxWidth(320), s.Align(s.Center), s.Padding(0, 12), s.Background(p.bar), s.Radius(7)).Children(func() {
			u.Text(name).Style(s.Font(o.Font), s.TextColor(p.ink), s.FontSize(14))
			u.Icon(iconChevronDown).Style(s.FontSize(14), s.TextColor(p.muted))
		})
	})
	row("字号", func() {
		v := o.Size
		if v == 0 {
			v = 16
		}
		a.iconState("减小字号", iconMinus, func() { o.Size = max(12, v-1); apply() }, v <= 12)
		label(fmt.Sprint(v), 14, p.ink)
		a.iconState("增大字号", iconPlus, func() { o.Size = min(28, v+1); apply() }, v >= 28)
	})
	group("写作")
	toggle("自动保存", &a.Manual, true)
	toggle("打字机滚动", &o.NoTypewriter, true)
	toggle("中英文之间自动加空格", &o.NoSpacing, true)
	toggle("括号与引号配对", &o.NoPair, true)
	toggle("默认复制纯文本", &o.PlainCopy, false)
	group("代码")
	toggle("自动换行", &o.NoWrap, true)
	toggle("粘贴时格式化代码", &o.NoFormat, true)
	group("快捷键")
	label("全局快捷键不可用时，仍可在窗口内按 "+commandKey("J")+"。", 12, p.muted)
	toggle("全局打开今日日记", &a.DisableHotkey, true)
	row("录入快捷键", func() {
		k, _ := u.ParseKeyShortcut(a.Hotkey)
		key := u.NewSignal(k)
		u.ShortcutRecorder(key).Label("录入快捷键").Placeholder("按下组合键")
		u.Watch(key.Get, func(v, prev u.KeyShortcut) {
			if v == prev || v == k && prev.IsZero() {
				return
			}
			a.Hotkey = v.Accelerator()
			if v.IsZero() {
				a.DisableHotkey = true
				a.Hotkey = "CmdOrCtrl+J"
			}
			a.hotkey()
			apply()
		})
	})
	u.DynamicOn(a.notice.Get, func(v string) {
		if v != "" {
			u.Text(v).Style(s.FontSize(12), s.TextColor(p.accent))
		}
	})
	group("工作区")
	label("点按名称切换工作区。移除只解除关联，文件保留在原目录。", 12, p.muted)
	journal := false
	for i, w := range a.Spaces {
		journal = journal || w.Journal
		u.Row().Style(s.Height(38), s.Align(s.Center)).Children(func() {
			name := filepath.Base(w.Root)
			if i == a.Active {
				name = "✓  " + name
			}
			a.button(name, func() { a.activate(i) }, true)
			u.Spacer()
			for _, by := range []int{-1, 1} {
				j := i + by
				if j < 0 || j >= len(a.Spaces) {
					continue
				}
				icon, title := iconChevronDown, "下移"
				if by < 0 {
					icon, title = iconUp, "上移"
				}
				a.icon(title, icon, func() {
					a.Spaces[i], a.Spaces[j] = a.Spaces[j], a.Spaces[i]
					if a.Active == i {
						a.Active = j
					} else if a.Active == j {
						a.Active = i
					}
					apply()
				})
			}
			a.button("移除…", func() {
				a.removing = i
				a.show("remove")
			}, false)
		})
	}
	u.Row().Children(func() {
		a.button("添加普通工作区", func() { a.choose(false) }, true)
		if !journal {
			a.button("添加日记工作区", func() { a.choose(true) }, true)
		}
	})
}
