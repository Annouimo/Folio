package ui

// 每个工作区保留一份当前会话。切换时仅预读相邻目录，不让过期请求接管焦点。
// change 按文档合并请求，停笔 700 ms 或持续输入约 4 秒时尝试保存。
// 组合输入和写盘期间延后。纯选区变化不推迟同一版本已安排的保存。

import (
	"encoding/json"
	"fmt"
	git "github.com/Annouimo/Folio/git"
	"github.com/Annouimo/Folio/journal"
	"github.com/Annouimo/Folio/markdown"
	"github.com/Annouimo/Folio/workspace"
	"github.com/egoist/mygo"
	u "github.com/egoist/mygo/ui"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Settings struct {
	Spaces                []*workspace.Space
	Active                int
	Appearance            int
	Manual, DisableHotkey bool
	Hotkey                string
	Writing               markdown.Preferences
}
type App struct {
	Settings
	Window              *mygo.Window
	dispatch            func(func())
	height              float32
	status              *u.Signal[string]
	config              string
	tick, nav           *u.Signal[int]
	notice              *u.Signal[string]
	panel               string
	field               *u.Signal[string]
	theme               *u.Theme
	p                   palette
	hidden              bool
	entries             []workspace.Entry
	months              map[string]map[int]bool
	month               time.Time
	scroller            *u.ScrollState
	generation, opening int
	pager               pager
	bodyShift           *u.Signal[float32]
	offset              *u.Signal[float32]
	settingsScroll      *u.ScrollState
	pendingAnchor       bool
	previews            map[*workspace.Space][]workspace.Entry
	removing            int
	review              git.Review
	suggested           string
	busy                bool
	phase, gitError     string
	gitScroll           *u.ScrollState
	success             *u.Signal[string]
	pending             *git.Review
	readyQuit           bool
	registered          bool
	queued              map[*workspace.Session]*pendingSave
}

func New(file string) *App {
	a := &App{bodyShift: u.NewSignal(float32(0)), success: u.NewSignal(""), offset: u.NewSignal(float32(0)), previews: map[*workspace.Space][]workspace.Entry{}, status: u.NewSignal(""), config: file, tick: u.NewSignal(0), nav: u.NewSignal(0), notice: u.NewSignal(""), queued: map[*workspace.Session]*pendingSave{}, scroller: u.NewScrollState(), months: map[string]map[int]bool{}}
	if file != "" {
		b, err := os.ReadFile(file)
		if err == nil {
			err = json.Unmarshal(b, &a.Settings)
		}
		if err != nil && !os.IsNotExist(err) {
			a.config = ""
			a.Settings = Settings{}
			a.warn(err)
		}
	}
	if a.Active < 0 || a.Active >= len(a.Spaces) {
		a.Active = 0
	}
	if a.Hotkey == "" {
		a.Hotkey = "CmdOrCtrl+J"
	}
	return a
}
func (a *App) warn(err error) {
	if err != nil {
		a.notice.Set(err.Error())
	}
}
func (a *App) updateStatus() {
	value := ""
	if d := a.doc(); d != nil {
		switch {
		case d.Failure != nil:
			value = "保存失败"
		case d.Writing:
			value = "保存中"
		case d.Dirty():
			value = "未保存"
		}
	}
	a.status.Set(value)
}
func (a *App) redraw()        { a.updateStatus(); a.tick.Set(a.tick.Peek() + 1) }
func (a *App) post(fn func()) { a.dispatch(fn) }
func (a *App) space() *workspace.Space {
	if len(a.Spaces) == 0 {
		return nil
	}
	return a.Spaces[a.Active]
}
func (a *App) doc() *workspace.Session {
	if w := a.space(); w != nil {
		return w.Current
	}
	return nil
}
func (a *App) remember() {
	if a.config == "" {
		return
	}
	for _, w := range a.Spaces {
		if w.Current != nil {
			w.Position = w.Current.Editor.Position()
		}
	}
	data, err := json.MarshalIndent(a.Settings, "", "  ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(a.config), 0700)
	}
	if err == nil {
		var f *os.File
		f, err = os.CreateTemp(filepath.Dir(a.config), "state-*")
		if err == nil {
			defer os.Remove(f.Name())
			_, err = f.Write(data)
			ce := f.Close()
			if err == nil {
				err = ce
			}
			if err == nil {
				err = os.Rename(f.Name(), a.config)
			}
		}
	}
	a.warn(err)
}
func (a *App) hotkey() {
	mygo.GlobalShortcut.UnregisterAll()
	a.registered = false
	if !a.DisableHotkey {
		if err := mygo.GlobalShortcut.Register(a.Hotkey, func() { a.Window.Show(); a.Window.Focus(); a.post(a.today) }); err != nil {
			a.warn(fmt.Errorf("全局快捷键不可用，仍可在窗口内使用 %s。%w", commandKey("J"), err))
		} else {
			a.registered = true
		}
	}
}
func (a *App) Start() {
	a.dispatch = a.Window.Update
	a.hotkey()
	if a.space() != nil {
		a.activate(a.Active)
	}
}
func (a *App) available() bool {
	if a.busy {
		return false
	}
	if d := a.doc(); d != nil && d.Editor.Composing() {
		a.notice.Set("请先确认或取消输入法候选")
		return false
	}
	return true
}

// 按工作区保存月历窗口和视口偏移，分页预览与落定共用同一现场。
// 旧配置无视口时定位今天，后续按本地年月恢复。
func (a *App) activate(i int) {
	if !a.available() || i < 0 || i >= len(a.Spaces) {
		return
	}
	a.opening++
	if old := a.doc(); old != nil && a.Active != i {
		old.Editor.ReleaseImages()
	}
	a.Active = i
	a.panel = ""
	w := a.space()
	if w.Expanded == nil {
		w.Expanded = map[string]bool{}
	}
	a.pendingAnchor = false
	a.entries = a.previews[w]
	// 只预读左右相邻的目录，不打开非活动正文。
	for _, j := range []int{i - 1, i + 1} {
		if j < 0 || j >= len(a.Spaces) {
			continue
		}
		next := a.Spaces[j]
		if _, ok := a.previews[next]; ok || next.Journal {
			continue
		}
		ex := maps.Clone(next.Expanded)
		go func() {
			tree, err := workspace.Tree(next.Root, ex)
			if err != nil {
				return
			}
			a.post(func() {
				if _, ok := a.previews[next]; !ok && a.space() != next && slices.Contains(a.Spaces, next) {
					a.previews[next] = tree
				}
			})
		}()
	}
	a.restoreSidebar(w)
	if w.Current != nil {
		w.Current.Editor.Focus()
	} else if w.Path != "" {
		a.open(w.Path, false, 0)
	} else if w.Journal {
		a.open(journal.Path(time.Now()), false, 0)
	}
	a.refresh()
	a.redraw()
	a.remember()
}
func (a *App) today() {
	if !a.available() {
		return
	}
	a.stopPaging()
	for i, w := range a.Spaces {
		if w.Journal {
			if i != a.Active {
				a.activate(i)
			}
			a.panel = ""
			now := time.Now()
			a.anchor(now)
			a.refresh()
			a.open(journal.Path(now), false, 1)
			return
		}
	}
	a.choose(true)
}
func (a *App) choose(j bool) {
	if !a.available() {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Directory: true, Parent: a.Window, Title: "选择工作区目录"})
		a.post(func() {
			if err != nil {
				a.warn(err)
				return
			}
			if len(paths) == 0 {
				return
			}
			root, err := filepath.EvalSymlinks(paths[0])
			if err != nil {
				a.warn(err)
				return
			}
			for i, w := range a.Spaces {
				if w.Root == root {
					if w.Journal != j {
						a.notice.Set("目录已关联，请先移除工作区再更改类型")
						return
					}
					a.activate(i)
					return
				}
				if j && w.Journal {
					a.notice.Set("已有日记工作区")
					return
				}
			}
			a.Spaces = append(a.Spaces, &workspace.Space{Root: root, Journal: j})
			a.activate(len(a.Spaces) - 1)
		})
	}()
}
func (a *App) remove() {
	i := a.removing
	if i < 0 || i >= len(a.Spaces) || !a.available() {
		return
	}
	w := a.Spaces[i]
	if d := w.Current; d != nil && (d.Dirty() || d.Writing) {
		a.notice.Set("请先保存正文")
		a.show("")
		return
	}
	delete(a.previews, w)
	a.Spaces = append(a.Spaces[:i], a.Spaces[i+1:]...)
	if i == a.Active && len(a.Spaces) > 0 {
		a.activate(min(i, len(a.Spaces)-1))
		return
	}
	if i < a.Active {
		a.Active--
	}
	a.show("")
	a.remember()
}
func (a *App) refresh() {
	w := a.space()
	if w == nil {
		return
	}
	a.generation++
	gen := a.generation
	m := a.month
	ex := maps.Clone(w.Expanded)
	go func() {
		var tree []workspace.Entry
		months := map[string]map[int]bool{}
		var err error
		if w.Journal {
			for i := -5; i <= 2; i++ {
				t := m.AddDate(0, i, 0)
				months[t.Format("2006/01")], err = journal.Month(w.Root, t)
				if err != nil {
					break
				}
			}
		} else {
			tree, err = workspace.Tree(w.Root, ex)
		}
		a.post(func() {
			if a.space() != w || gen != a.generation {
				return
			}
			a.warn(err)
			a.entries = tree
			a.previews[w] = tree
			if w.Journal {
				a.months = months
			}
			a.nav.Set(a.nav.Peek() + 1)
		})
	}()
}
func (a *App) open(p string, create bool, history int) { a.openPanel(p, create, history, "") }
func (a *App) openPanel(p string, create bool, history int, panel string) {
	a.interruptTurn()
	w := a.space()
	if w == nil || !a.available() {
		return
	}
	if !strings.EqualFold(filepath.Ext(p), ".md") {
		a.notice.Set("请输入 Markdown 文件名")
		return
	}
	a.opening++

	id := a.opening
	var expected uint64
	if d := w.Current; d != nil {
		expected = d.Editor.Revision()
		if d.Path == p && !create && history != 3 {
			a.show(panel)
			if panel == "rename" {
				a.field.Set(p)
			}
			return
		}
		if d.Writing {
			a.notice.Set("正在保存，请稍后重试")
			return
		}
		if d.Dirty() && history != 3 {
			if a.Manual {
				a.notice.Set("请先按 " + commandKey("S") + " 保存当前文档")
				return
			}
			a.save(d, func() {
				if a.opening == id && !d.Dirty() {
					a.openPanel(p, create, history, panel)
				}
			})
			return
		}
	}
	go func() {
		d, err := workspace.Open(w.Root, p, w.Journal, create)
		a.post(func() {
			if id != a.opening || a.space() != w {
				return
			}
			if err != nil {
				a.warn(err)
				return
			}
			if cur := w.Current; cur != nil && (cur.Editor.Composing() || cur.Writing || cur.Editor.Revision() != expected || cur.Dirty() && history != 3) {
				a.notice.Set("正文已变化，请重新选择")
				return
			}
			if history == 0 && d.Disk.Exists {
				d.Editor.Restore(w.Position)
			}
			if history == 1 && w.Current != nil {
				w.Back = append(w.Back, w.Path)
				w.Forward = nil
			}
			if history == -1 {
				w.Forward = append(w.Forward, w.Path)
				w.Back = w.Back[:len(w.Back)-1]
			}
			if history == 2 {
				w.Back = append(w.Back, w.Path)
				w.Forward = w.Forward[:len(w.Forward)-1]
			}
			if old := w.Current; old != nil {
				if t := a.queued[old]; t != nil {
					t.Stop()
					delete(a.queued, old)
				}
			}
			w.Current = d
			w.Path = p
			d.Editor.Focus()
			a.panel = ""
			if panel != "" {
				a.show(panel)
				a.field.Set(p)
			}
			a.redraw()
			a.remember()
		})
	}()
}

type pendingSave struct {
	*time.Timer
	revision uint64
}

func (a *App) change(d *workspace.Session) {
	a.updateStatus()
	if a.Manual || !d.Dirty() || d.Failure != nil || a.dispatch == nil {
		return
	}
	// Selection-only notifications must not postpone a pending save.
	rev := d.Editor.Revision()
	if t := a.queued[d]; t != nil && t.revision == rev {
		return
	}
	now := time.Now()
	if d.First.IsZero() {
		d.First = now
	}
	d.Last = now
	if t := a.queued[d]; t != nil {
		t.Stop()
	}
	delay := min(700*time.Millisecond, time.Until(d.First.Add(4*time.Second)))
	timer := &pendingSave{revision: rev}
	timer.Timer = time.AfterFunc(max(time.Millisecond, delay), func() {
		a.post(func() {
			if a.queued[d] != timer {
				return
			}
			delete(a.queued, d)
			if a.Manual {
				return
			}
			if d.Editor.Composing() || d.Writing {
				d.First = time.Time{}
				a.change(d)
				return
			}
			a.save(d, nil)
		})
	})
	a.queued[d] = timer
}
func (a *App) save(d *workspace.Session, next func()) {
	if d == nil {
		return
	}
	if d.Editor.Composing() {
		a.notice.Set("确认候选后再保存")
		return
	}
	if d.Writing {
		return
	}
	if !d.Dirty() {
		if next != nil {
			next()
		}
		return
	}
	if t := a.queued[d]; t != nil {
		t.Stop()
		delete(a.queued, d)
	}
	first := !d.Disk.Exists
	d.Begin(a.post, func() {
		a.updateStatus()
		if d.Failure != nil {
			a.notice.Set(d.Path + " · " + d.Failure.Error())
			return
		}
		if first {
			a.refresh()
		}
		if d.Dirty() {
			a.change(d)
		} else if next != nil {
			next()
		}
	})
	a.updateStatus()
}
func (a *App) Quit() bool {
	if a.readyQuit {
		return true
	}
	if a.busy {
		return false
	}
	for _, w := range a.Spaces {
		if d := w.Current; d != nil {
			if d.Editor.Composing() {
				a.notice.Set("请先结束中文输入")
				return false
			}
			if d.Writing {
				time.AfterFunc(100*time.Millisecond, func() { a.post(mygo.App.Quit) })
				return false
			}
			if d.Dirty() {
				if a.Manual {
					if w != a.space() {
						for i, x := range a.Spaces {
							if x == w {
								a.activate(i)
								break
							}
						}
					}
					a.show("quit")
					return false
				}
				a.save(d, mygo.App.Quit)
				return false
			}
		}
	}
	a.remember()
	a.readyQuit = true
	mygo.GlobalShortcut.UnregisterAll()
	return true
}
func (a *App) Closing() bool { a.remember(); return a.readyQuit }

func (a *App) CanReopen() bool { return u.Cmd == u.Super || a.registered }
func commandKey(key string) string {
	if u.Cmd == u.Super {
		return "⌘" + key
	}
	return "Ctrl+" + key
}
