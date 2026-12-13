package ui

// 顶部用 Lucide 日历或文件夹图标配工作区名，无下拉箭头、切换菜单或底部图标栏。
// 普通工作区右侧提供新建入口，沿用 ArcMD 的文件树与文件操作。
// 日记工作区只显示连续月历，顶部另有“今天”。周一开周，年月标题左对齐。
// 参考原型的侧栏宽度和密度，常规窗口可见约三个月，本月靠下，向上回顾。
// 按窗口高度自然裁切，不固定三个月。滚动月份不切换正文，点击日期才打开。
//
// 已有日记用正常字色，缺记与未来日期稍淡。今天用强调色，选中日期用圆形背景，
// 两者重合时优先保证选中文字清晰。不画圆点、热力图或明显的月份分隔线。

import (
	"fmt"
	"github.com/Annouimo/Folio/journal"
	"github.com/Annouimo/Folio/workspace"
	s "github.com/egoist/mygo/style"
	u "github.com/egoist/mygo/ui"
	"path/filepath"
	"time"
)

const rail = 252

func monthHeight(m time.Time) float32 {
	return 42 + float32(((int(m.Weekday())+6)%7+m.AddDate(0, 1, -1).Day()+6)/7)*30
}
func (a *App) restoreSidebar(w *workspace.Space) {
	a.scroller = u.NewScrollState()
	if !w.Journal {
		return
	}
	m, err := time.ParseInLocation("2006-01", w.CalendarMonth, time.Local)
	if err != nil {
		a.anchor(time.Now())
		return
	}
	a.month = m
	a.scroller.ScrollTo(0, max(0, w.CalendarY))
}
func (a *App) placeMonth(y float32) {
	w := a.space()
	y = max(0, y)
	if w != nil && w.Journal {
		w.CalendarMonth = a.month.Format("2006-01")
		w.CalendarY = y
	}
	a.scroller.ScrollTo(0, y)
}
func (a *App) anchor(d time.Time) {
	a.month = time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, d.Location())
	// 只在显式定位时设置目标。窗口尚未布局时等首帧，后续滚动不再校准。
	y := float32(0)
	for i := -5; i <= 0; i++ {
		y += monthHeight(a.month.AddDate(0, i, 0))
	}
	a.placeMonth(y - a.height + 138)
	a.pendingAnchor = a.height == 0
}
func (a *App) side() {
	w := a.space()
	p := a.p
	u.Column().Style(s.Width(rail), s.NoShrink(true), s.Height(s.Fill), s.Padding(0, 14, 10, 14)).ContextMenu(func(m *u.Menu) {
		m.Item("刷新").OnClick(a.refresh)
		if !w.Journal {
			m.Item("新建文件夹").OnClick(func() { a.show("folder") })
		}
	}).Children(func() {
		u.Row().Style(s.Height(44), s.Align(s.Center)).Children(func() {
			glyph := iconFolder
			if w.Journal {
				glyph = iconCalendar
			}
			u.Icon(glyph).Style(s.FontSize(17), s.TextColor(p.ink))
			u.Box().Style(s.Width(10))
			label(filepath.Base(w.Root), 14, p.ink)
			u.Spacer()
			if w.Journal {
				a.button("今天", a.today, false)
			} else {
				a.icon("新建文档", iconPlus, func() { a.show("new") })
			}
		})
		if w.Journal {
			u.Row().Style(s.Height(28), s.Align(s.Center)).Children(func() {
				for _, day := range "一二三四五六日" {
					u.Box().Style(s.Width(32), s.Align(s.Center)).Children(func() { label(string(day), 12, p.muted) })
				}
			})
		}
		if w.Journal && a.dispatch != nil {
			// 靠近边界时换入相邻两个月，并补偿移入/移出月份的准确高度。
			scroll := a.scroller
			first := true
			u.Watch(scroll.Y, func(y, prev float32) {
				if first {
					first = false
					return
				}
				if scroll != a.scroller || a.space() != w {
					return
				}
				restore := y == w.CalendarY
				w.CalendarY = y
				if restore {
					return
				}
				maxY := scroll.MaxY()
				if maxY < 240 || prev == y {
					return
				}
				delta := 0
				if y < 100 && y < prev {
					delta = -2
				} else if maxY-y < 100 && y > prev {
					delta = 2
				}
				if delta == 0 {
					return
				}
				a.shiftMonths(delta, y)
			})
		}
		u.DynamicOn(a.nav.Get, func(int) {
			u.ScrollView().Scrollbars(!w.Journal).Style(s.Grow(1), s.MinHeight(0)).TrackScroll(a.scroller).Children(func() {
				if w.Journal {
					var top float32
					for i := -5; i <= 2; i++ {
						m := a.month.AddDate(0, i, 0)
						a.calendar(m, top)
						top += monthHeight(m)
					}
				} else {
					for _, entry := range a.entries {
						name := filepath.Base(entry.Path)
						glyph := iconFile
						if entry.Dir {
							glyph = iconFolder
						} else {
							name = name[:len(name)-3]
						}
						item := u.Row().Style(s.Height(33), s.Align(s.Center), s.Radius(7), s.PaddingLeft(8+float32(entry.Depth)*14), s.Hover(s.Background(p.accent.Alpha(.09))))
						if entry.Path == w.Path {
							item.Style(s.Background(p.accent.Alpha(.15)))
						}
						if entry.Dir {
							item.ContextMenu(func(m *u.Menu) {
								for _, op := range []struct{ name, id string }{{"新建文档", "new"}, {"新建文件夹", "folder"}} {
									m.Item(op.name).OnClick(func() {
										a.show(op.id)
										if a.panel == op.id {
											a.field.Set(entry.Path + "/")
										}
									})
								}
								m.Separator()
								m.Item("刷新").OnClick(a.refresh)
							})
						} else {
							item.ContextMenu(func(m *u.Menu) {
								for _, op := range []struct{ name, id string }{{"移动或重命名", "rename"}, {"归档…", "archive"}} {
									m.Item(op.name).OnClick(func() { a.openPanel(entry.Path, false, 1, op.id) })
								}
								m.Separator()
								m.Item("刷新").OnClick(a.refresh)
							})
						}
						item.OnClick(func() {
							if entry.Dir {
								if w.Expanded == nil {
									w.Expanded = map[string]bool{}
								}
								w.Expanded[entry.Path] = !w.Expanded[entry.Path]
								a.refresh()
							} else {
								a.open(entry.Path, false, 1)
							}
						}).Children(func() {
							if entry.Dir {
								chevron := iconChevronRight
								if w.Expanded[entry.Path] {
									chevron = iconChevronDown
								}
								u.Icon(chevron).Style(s.FontSize(13), s.TextColor(p.muted))
							}
							if !entry.Dir {
								u.Box().Style(s.Width(13))
							}
							u.Icon(glyph).Style(s.FontSize(15), s.TextColor(p.muted))
							u.Box().Style(s.Width(8))
							label(name, 14, p.ink)
						})
					}
				}
			})
		})
	})
}

// 隐藏日历右侧常驻滚动条，保留滚动，滚动反馈不得遮挡周日列。
// 初次定位和回到今天时将本月完整放在视口下部，优先展示历史月份。手动滚动不回拉。
// 月份标题经过固定星期栏时避免半截文字重叠，跨月补页不跳动。
// 选中日期与正在浏览的月份相互独立。普通选日、补页和取消滑动保持视口。
// 仅初次无现场、今天按钮和 ⌘J 主动定位本月。恢复偏移时避免触发额外补月。
func (a *App) calendar(m time.Time, top float32) {
	p := a.p
	today := time.Now()
	days := a.months[m.Format("2006/01")]
	lead := (int(m.Weekday()) + 6) % 7
	last := m.AddDate(0, 1, -1).Day()
	u.Column().Style(s.Height(monthHeight(m)), s.NoShrink(true)).Children(func() {
		u.Row().Style(s.Height(42), s.Align(s.Center), s.PaddingLeft(7)).Children(func() {
			scroll := a.scroller
			u.Text(m.Format("2006 年 1 月")).Style(s.Opacity(func() float32 {
				if scroll.Y() > top+11 {
					return 0
				}
				return 1
			}), s.FontSize(14), s.FontWeight(600), s.TextColor(p.ink))
		})
		for row := 0; row*7 < last+lead; row++ {
			u.Row().Style(s.Height(30)).Children(func() {
				for col := 0; col < 7; col++ {
					day := row*7 + col - lead + 1
					u.Box().Style(s.Width(32), s.Height(30), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
						if day < 1 || day > last {
							return
						}
						d := m.AddDate(0, 0, day-1)
						path := journal.Path(d)
						c := p.muted
						if days[day] && !d.After(today) {
							c = p.ink
						}
						weight := 400
						if path == journal.Path(today) {
							c = p.accent
							weight = 700
						}
						cell := u.Box().Style(s.Width(27), s.Height(27), s.Align(s.Center), s.Justify(s.Center), s.Radius(14), s.Hover(s.Background(p.accent.Alpha(.12))))
						if path == a.space().Path {
							cell.Style(s.Background(p.accent))
							c = p.bar
							weight = 600
						}
						cell.Label(d.Format(time.DateOnly)).OnClick(func() { a.open(path, false, 1) }).Children(func() {
							u.Text(fmt.Sprint(day)).Style(s.FontSize(13), s.FontWeight(weight), s.TextColor(c))
						})
					})
				}
			})
		}
	})
}

// 导航窗口变化不重建正文，旧栏位与新栏位的交集沿用已有结果。
func (a *App) shiftMonths(delta int, y float32) {
	first := a.month.AddDate(0, -5, 0)
	for i := 0; i < delta; i++ {
		y -= monthHeight(first.AddDate(0, i, 0))
	}
	for i := -1; i >= delta; i-- {
		y += monthHeight(first.AddDate(0, i, 0))
	}
	a.month = a.month.AddDate(0, delta, 0)
	a.placeMonth(y)
	a.nav.Set(a.nav.Peek() + 1)
	a.refresh()
}
