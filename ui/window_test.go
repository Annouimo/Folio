package ui

import (
	git "github.com/Annouimo/Folio/git"
	"github.com/Annouimo/Folio/markdown"
	"github.com/Annouimo/Folio/workspace"
	u "github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func demo(j bool) *App {
	a := New("")
	day := time.Date(2026, 12, 12, 0, 0, 0, 0, time.Local)
	w := &workspace.Space{Root: "Journal", Journal: j, Path: "2026/12/2026-12-12.md"}
	src := "# 冬日的河岸\n\n早上七点，推开窗时，河对岸的树只剩下细细的轮廓。昨晚下过雨，石阶上还积着水。\n\n沿着堤岸慢慢走了半小时，经过旧书店时，老板刚好把门打开。今天想记下三个细节。\n\n- 一只白鹭掠过桥洞，水面晃了一下\n- 面包店的第一炉可颂，黄油的香味\n- 风把梧桐叶吹进了自行车筐\n\n## 下午的阅读\n\n读到一段关于**时间与记忆**的文字。在 Folio 里翻到去年今天的日记，发现也写到了这条河。\n\n> 同一条路，慢下来就能看到不同的东西。\n\n#散步  #阅读"
	if !j {
		a.Appearance = 2
		w.Root = "随笔"
		w.Path = "数学笔记/高斯积分.md"
		w.Expanded = map[string]bool{"数学笔记": true}
		a.entries = []workspace.Entry{{Path: "数学笔记", Dir: true}, {Path: "数学笔记/傅里叶级数.md", Depth: 1}, {Path: w.Path, Depth: 1}, {Path: "读书札记", Dir: true}, {Path: "城市漫步.md"}, {Path: "灵感清单.md"}}
		src = "# 高斯积分\n\n今天从一维积分出发，试着用**极坐标**重新理解它。设 $I=\\int_{-\\infty}^{\\infty} e^{-x^2} dx$，平方后得到二维积分。\n\n$$\nI^2=\\int_0^{2\\pi}\\int_0^\\infty e^{-r^2}r\\,dr\\,d\\theta=\\pi\n$$\n\n## 数值验证\n\n取有限区间上的中点近似，逐步减小步长。\n\n```go\nsum := 0.0\nfor x := -6.0; x < 6; x += 0.001 {\n    sum += math.Exp(-x*x) * 0.001\n}\n```\n\n结果趋近于 $\\sqrt{\\pi}$。"
	}
	ed := markdown.New(src)
	ed.Focus()
	w.Current = &workspace.Session{Editor: ed, Root: w.Root, Path: w.Path}
	a.Spaces = []*workspace.Space{w}
	a.anchor(day)
	for i := -5; i <= 0; i++ {
		a.months[day.AddDate(0, i, 0).Format("2006/01")] = map[int]bool{1: true, 2: true, 4: true, 5: true, 8: true, 9: true, 10: true, 12: true, 16: true, 18: true, 19: true, 23: true, 25: true, 29: true}
	}
	return a
}
func TestWindow(t *testing.T) {
	for _, mode := range []string{"journal", "writing", "welcome", "settings", "commit", "dark", "more", "preferences", "swipe", "template", "git-dark", "writing-light", "settings-dark", "more-dark"} {
		a := demo(mode != "writing" && mode != "writing-light")
		if mode == "writing-light" {
			a.Appearance = 1
		}
		if strings.HasSuffix(mode, "-dark") {
			a.Appearance = 2
		}
		if mode == "template" {
			a.Appearance = 2
			src := "## 日志\n\n- "
			a.doc().Editor = markdown.NewAt(src, len(src))
			a.doc().Editor.Focus()
		}
		if mode == "swipe" {
			other := demo(false)
			a.Spaces = append(a.Spaces, other.space())
			a.previews[other.space()] = other.entries
		}
		if mode == "git-dark" {
			a.Appearance = 2
		}
		if mode == "welcome" {
			a = New("")
		}
		if mode == "commit" || mode == "git-dark" {
			a.show("git")
			a.review = git.Review{Branch: "dev", Target: "origin/dev", Changes: []git.Change{
				{Path: "2026/12/2026-12-10.md", Kind: "?"},
				{Path: "2026/12/2026-12-11.md", Kind: "?"},
				{Path: "2026/12/2026-12-12.md", Kind: "?"},
				{Path: "template.md", Kind: "M"}, {Path: "草稿.md", Kind: "D"},
			}}
			a.review.Defaults(time.Date(2026, 12, 12, 7, 30, 0, 0, time.Local))
			a.suggested = a.review.Suggest()
			a.field.Set(a.suggested)
		}
		if mode == "dark" || mode == "preferences" {
			a.Appearance = 2
		}
		if mode == "preferences" {
			a.Spaces = append(a.Spaces, demo(false).space())
		}
		if mode == "settings-dark" || mode == "settings" || mode == "preferences" {
			a.show("settings")
		}
		tt := u.NewTester(a.View, 1180, 800)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		if strings.HasPrefix(mode, "more") {
			if err := tt.Click("更多"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(300 * time.Millisecond)
		}
		if mode == "preferences" {
			a.settingsScroll.ScrollTo(0, 2000)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
		}
		if mode == "swipe" {
			tt.Scroll(u.Point{X: 100, Y: 300}, 132, 0)
			tt.Frame()
		}
		if dir := os.Getenv("FOLIO_SHOTS"); dir != "" {
			f, err := os.Create(filepath.Join(dir, mode+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err = png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
		if strings.HasPrefix(mode, "more") {
			tt.Key(0, u.KeyEscape)
			tt.Frame()
			before := a.doc().Editor.Text()
			tt.Type("新")
			if a.doc().Editor.Text() == before {
				t.Fatal("menu focus")
			}
		}
		if mode == "commit" {
			a.field.Set("journal: 自定义说明")
			if err := tt.Click("选择 template.md"); err != nil {
				t.Fatal(err)
			}
			if a.field.Peek() != "journal: 自定义说明" || !a.review.Changes[3].Selected {
				t.Fatal("selection or message lost")
			}
		}
		if mode == "journal" || mode == "writing" {
			before := a.doc().Editor.Text()
			tt.Type("新")
			if before == a.doc().Editor.Text() {
				t.Fatal("input was lost")
			}
		}
	}
}
func BenchmarkVisibleInput(b *testing.B) {
	a := demo(true)
	tt := u.NewTester(a.View, 1180, 800)
	tt.Frame()
	for b.Loop() {
		tt.Type("字")
		tt.Frame()
	}
}

// 用可控主线程队列复现打开、编辑、切换、异步保存和恢复。
func TestWorkspaceLifecycle(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "template.md"), []byte("早{{cursor}}好"), 0600); err != nil {
		t.Fatal(err)
	}
	a := New(filepath.Join(t.TempDir(), "session.json"))
	tasks := make(chan func(), 64)
	a.dispatch = func(f func()) { tasks <- f }
	wait := func(done func() bool) {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for !done() {
			select {
			case fn := <-tasks:
				fn()
			case <-timeout:
				t.Fatal("timeout", a.notice.Peek())
			}
		}
	}
	a.Spaces = []*workspace.Space{{Root: root, Journal: true}, {Root: t.TempDir()}}
	tt := u.NewTester(a.View, 1100, 740)
	tt.Frame()
	a.activate(0)
	wait(func() bool { return a.doc() != nil })
	tt.Frame()
	d := a.doc()
	month := a.month

	tt.Scroll(u.Point{X: 100, Y: 320}, 0, -1800)

	tt.Advance(time.Second)
	if !a.month.Before(month) || d != a.doc() {
		t.Fatal("calendar did not advance independently", month, a.month)
	}
	if d.Editor.Position().Caret != 1 {
		t.Fatal(d.Editor.Position())
	}
	tt.Compose("shang", 5)
	if !d.Editor.Composing() || d.Dirty() {
		t.Fatal("uncommitted IME text")
	}
	a.activate(1)
	if a.Active != 0 {
		t.Fatal("switched mid-composition")
	}
	tt.Type("上")
	tt.Frame()
	if d.Editor.Text() != "早上好" {
		t.Fatal(d.Editor.Text())
	}
	a.activate(1)
	tt.Frame()
	wait(func() bool { return d.Disk.Exists && !d.Writing })
	if d.Disk.Text != "早上好\n" {
		t.Fatal(d.Disk)
	}
	a.activate(0)
	tt.Frame()
	if a.doc() != d {
		t.Fatal("lost resident document")
	}
	a.Manual = true
	d.Editor.Undo()
	if d.Editor.Text() != "早好" {
		t.Fatal("undo history lost")
	}
	d.Editor.Redo()
	a.remember()
	b := New(a.config)
	if b.space().Root != root || b.space().Position.Caret != d.Editor.Position().Caret {
		t.Fatal("restore")
	}
}

func TestFrameSamples(t *testing.T) {
	if os.Getenv("FOLIO_MEASURE") == "" {
		t.Skip("set FOLIO_MEASURE for timing")
	}
	a := demo(true)
	other := demo(false).space()
	a.Spaces = append(a.Spaces, other)
	start := time.Now()
	tt := u.NewTester(a.View, 1180, 800)
	tt.Frame()
	t.Log("first frame, resident text", time.Since(start))
	sample := func(name string, n int, fn func(int)) {
		times := make([]time.Duration, n)
		for i := range times {
			start := time.Now()
			fn(i)
			times[i] = time.Since(start)
		}
		slices.Sort(times)
		t.Logf("%s n=%d median=%v p95=%v max=%v", name, n, times[n/2], times[(n*95+99)/100-1], times[n-1])
	}
	sample("text event to frame", 300, func(i int) { tt.Type("写") })
	if !strings.Contains(a.doc().Editor.Text(), strings.Repeat("写", 300)) {
		t.Fatal("lost input")
	}
	sample("resident remount", 100, func(i int) { a.Active = (i + 1) % 2; a.doc().Editor.Focus(); a.redraw(); tt.Frame() })
	sample("text event through CPU raster", 50, func(i int) { tt.Type("字"); tt.Image() })
}

func TestPagerAndSettings(t *testing.T) {
	a := demo(true)
	other := demo(false)
	a.Spaces = append(a.Spaces, other.space())
	a.previews[other.space()] = other.entries
	a.dispatch = func(f func()) {}
	tt := u.NewTester(a.View, 1180, 800)
	tt.Frame()
	tt.Advance(time.Second)
	d := a.doc()
	tt.Type("试")
	pos := d.Editor.Position()
	pt := u.Point{X: 80, Y: 280}
	tt.Scroll(u.Point{X: 600, Y: 240}, 200, 0)
	if a.pager.moving() {
		t.Fatal("editor scroll")
	}
	tt.Scroll(pt, 70, 0)
	if a.offset.Peek() >= 0 || a.doc() != d {
		t.Fatal("no tracking", a.pager, a.offset.Peek())
	}
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	if a.doc() != d || a.offset.Peek() != 0 {
		t.Fatal("cancel")
	}
	tt.Scroll(pt, 170, 0)
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	if a.Active != 1 {
		t.Fatal("slow drag", a.pager)
	}
	tt.SetReduceMotion(true)
	tt.Scroll(pt, -24, 0)
	tt.Advance(15 * time.Millisecond)
	tt.Scroll(pt, -25, 0)
	tt.Advance(time.Second)
	if a.doc() != d || d.Editor.Position() != pos || a.offset.Peek() != 0 {
		t.Fatal("flick", a.Active, d.Editor.Position(), pos)
	}
	tt.Key(u.Cmd, u.KeyComma)
	if a.panel != "settings" {
		t.Fatal("shortcut")
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Key(0, u.KeyEscape)

	tt.Advance(time.Second)
	if a.panel != "" || pos != d.Editor.Position() {
		t.Fatal("restore", a.panel, d.Editor.Position(), pos)
	}
	before := d.Editor.Text()
	tt.Type("写")
	if before == d.Editor.Text() {
		t.Fatal("focus")
	}
}

func TestPagerBoundaries(t *testing.T) {
	a := demo(true)
	now := time.Now()
	scroll := func(x float32, momentum bool) bool {
		now = now.Add(15 * time.Millisecond)
		return a.pagerScroll(u.ScrollEvent{DX: x, Precise: true, Momentum: momentum}, now)
	}
	if scroll(120, false) {
		t.Fatal("single workspace")
	}
	a.Spaces = append(a.Spaces, demo(false).space())
	now = now.Add(time.Second)
	scroll(-120, false)
	if a.pager.swipe >= 0 || a.pager.swipe < -0.25 {
		t.Fatal("edge", a.pager.swipe)
	}
	scroll(0, true)
	scroll(160, false)
	// 保持每次事件间隔小于松手阈值，同时让初始位移移出末段采样窗口。
	now = now.Add(35 * time.Millisecond)
	scroll(-60, false)
	now = now.Add(35 * time.Millisecond)
	scroll(-60, false)
	if a.Active != 0 || a.pager.axis != axisHorizontal || a.opening != 0 {
		t.Fatal("changed before release")
	}
	scroll(0, true)
	if a.Active != 0 || a.opening != 0 {
		t.Fatal("reversal")
	}
	scroll(500, true)
	if a.Active != 0 {
		t.Fatal("momentum")
	}
}

func TestCalendarIndependentOfToday(t *testing.T) {
	a := demo(true)
	a.config = filepath.Join(t.TempDir(), "session.json")
	a.dispatch = func(func()) {}
	a.Spaces = append(a.Spaces, demo(false).space())
	w := a.space()
	now := time.Now()
	w.Path = now.Format("2006/01/2006-01-02.md")
	w.Current.Path = w.Path
	a.month = time.Date(now.Year()-1, 6, 1, 0, 0, 0, 0, time.Local)
	a.placeMonth(478)
	a.pendingAnchor = false
	tt := u.NewTester(a.View, 1100, 720)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Scroll(u.Point{X: 110, Y: 340}, 0, 39)
	tt.Advance(time.Second)
	y, month := a.scroller.Y(), a.month
	if y == 478 || w.CalendarY != y {
		t.Fatal("no manual scroll", y, w.CalendarY)
	}
	check := func(b *App) {
		t.Helper()
		if b.month != month || b.scroller.Y() != y || b.space().Path != w.Path {
			t.Fatal("shifted", b.month, b.scroller.Y(), y, b.space().Path)
		}
	}
	a.open(w.Path, false, 1)
	tt.Frame()
	check(a)
	tt.Resize(940, 690)
	tt.Frame()
	check(a)
	a.activate(1)
	tt.Frame()
	b := New("")
	b.Settings = a.Settings
	b.Active = 0
	b.restoreSidebar(w)
	view := u.NewTester(b.View, 940, 690)
	view.Frame()
	check(b)
	a.activate(0)
	tt.Frame()
	tt.Advance(time.Second)
	check(a)
	a.remember()
	restored := New(a.config)
	restored.restoreSidebar(restored.space())
	r := u.NewTester(restored.View, 940, 690)
	r.Frame()
	r.Advance(time.Second)
	check(restored)
	tt.Key(u.Cmd, u.KeyJ)
	tt.Advance(time.Second)
	if a.month.Format("2006-01") != now.Format("2006-01") {
		t.Fatal("today")
	}
}
func TestRelativeTitle(t *testing.T) {
	if parentPath("AGENTS.md") != "" || parentPath("文艺/第一幕.md") != "文艺" {
		t.Fatal("parent")
	}
	a := demo(false)
	a.space().Path = "AGENTS.md"
	tt := u.NewTester(a.View, 760, 480)
	tt.Frame()
	if !tt.HasText("AGENTS.md") {
		t.Fatal("root title")
	}
	if err := tt.Click("切换侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if tt.HasText(a.space().Root) || !tt.HasText("AGENTS.md") {
		t.Fatal("duplicate")
	}
}

func TestQuitDuringWriteAndSeparatePaths(t *testing.T) {
	a := New("")
	tasks := make(chan func(), 20)
	a.dispatch = func(fn func()) { tasks <- fn }
	for _, word := range []string{"甲", "乙"} {
		root := t.TempDir()
		d, err := workspace.Open(root, "同名.md", false, true)
		if err != nil {
			t.Fatal(err)
		}
		a.Spaces = append(a.Spaces, &workspace.Space{Root: root, Path: d.Path, Current: d})
		d.Editor.Insert(word)
		a.save(d, nil)
	}
	if a.Quit() {
		t.Fatal("quit during write")
	}
	// 刷新目录也会入队，不能用回调数量推断写入完成。
	for a.Spaces[0].Current.Writing || a.Spaces[1].Current.Writing {
		select {
		case f := <-tasks:
			f()
		case <-time.After(5 * time.Second):
			t.Fatal("save timeout")
		}
	}
	for i, w := range a.Spaces {
		b, err := os.ReadFile(filepath.Join(w.Root, w.Path))
		if err != nil || strings.TrimSpace(string(b)) != []string{"甲", "乙"}[i] {
			t.Fatal("wrong workspace", err, string(b))
		}
	}
}
func TestSuccessExpires(t *testing.T) {
	a := demo(true)
	tt := u.NewTester(a.View, 900, 640)
	tt.Frame()
	a.success.Set("完成")
	a.notice.Set("持久错误")
	tt.Frame()
	tt.Advance(4 * time.Second)
	if a.success.Peek() != "" || a.notice.Peek() == "" {
		t.Fatal("notification lifetime")
	}
}

func TestInterruptSidebar(t *testing.T) {
	for _, j := range []bool{true, false} {
		for _, reduce := range []bool{true, false} {
			a := demo(j)
			tt := u.NewTester(a.View, 1100, 650)
			tt.SetPreferences(u.Preferences{ReduceMotion: reduce})
			tt.Frame()
			ed := a.doc().Editor
			ed.Restore(markdown.Position{Anchor: 1, Caret: 3})
			tt.Frame()
			pos, month := ed.Position(), a.month
			x := func() float32 {
				r, ok := tt.Find("文档")
				if !ok {
					t.Fatal("missing editor")
				}
				return r.X
			}
			initial := x()
			click := func() {
				if err := tt.Click("切换侧栏"); err != nil {
					t.Fatal(err)
				}
			}
			click()
			tt.Advance(60 * time.Millisecond)
			mid := x()
			if mid >= initial || (!reduce && mid < 30) || (reduce && mid > 30) {
				t.Fatal("transition", j, reduce, initial, mid)
			}
			click()
			tt.Advance(time.Second)
			tt.Frame()
			if a.hidden || a.doc().Editor != ed || ed.Position() != pos || !a.month.Equal(month) || x() != initial {
				t.Fatal("lost workspace", j, reduce, ed.Position(), pos, x())
			}
		}
	}
}

func TestSelectionKeepsPendingSaveDeadline(t *testing.T) {
	a := demo(true)
	a.dispatch = func(func()) {}
	d := a.doc()
	defer func() {
		if pending := a.queued[d]; pending != nil {
			pending.Stop()
		}
	}()
	d.Editor.Insert("字")
	a.change(d)
	first := a.queued[d]
	if first == nil {
		t.Fatal("missing save timer")
	}
	d.Editor.Restore(markdown.Position{Anchor: 0, Caret: 1})
	a.change(d)
	if a.queued[d] != first {
		t.Fatal("selection postponed save")
	}
	d.Editor.Insert("改")
	a.change(d)
	if a.queued[d] == nil || a.queued[d] == first {
		t.Fatal("edit did not reschedule save")
	}
}

func TestWritingTurn(t *testing.T) {
	a := demo(true)
	a.Manual = true
	a.dispatch = func(func()) {}
	other := demo(false)
	a.Spaces = append(a.Spaces, other.space())
	a.previews[other.space()] = other.entries
	tt := u.NewTester(a.View, 1180, 800)
	defer tt.Close()
	tt.Frame()
	tt.Advance(time.Second)
	old := a.doc()
	tt.Type("旧")
	before := old.Editor.Text()
	save := func(name string) {
		if dir := os.Getenv("FOLIO_SHOTS"); dir != "" {
			f, err := os.Create(filepath.Join(dir, "turn-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err = png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	pt := u.Point{X: 100, Y: 300}
	tt.Scroll(pt, 170, 0)
	if a.bodyShift.Peek() != 0 || a.doc() != old {
		t.Fatal("preview moved text")
	}
	save("preview")
	var out, in bool
	for range 24 {
		tt.Advance(0)
		x := a.bodyShift.Peek()
		if x < 0 && !out {
			out = true
			save("out")
			if a.doc() != old {
				t.Fatal("early swap")
			}
		}
		if x > 0 && !in {
			in = true
			save("in")
			if a.doc() == old {
				t.Fatal("stale editor")
			}
		}
	}
	if !in || !out || a.pager.turn != nil || a.bodyShift.Peek() != 0 {
		t.Fatal(in, out, a.Active, a.pager.turn)
	}
	save("done")
	tt.Type("新")
	if old.Editor.Text() != before || !strings.Contains(a.doc().Editor.Text(), "新") {
		t.Fatal("wrong input target")
	}
	tt.Scroll(pt, -170, 0)
	tt.Advance(100 * time.Millisecond)
	tt.Scroll(pt, 170, 0)
	tt.Advance(time.Second)
	if a.Active != 1 || a.pager.turn != nil || a.bodyShift.Peek() != 0 {
		t.Fatal("interruption", a.Active)
	}
	tt.SetReduceMotion(true)
	tt.Scroll(pt, -170, 0)
	tt.Advance(time.Second)
	if a.doc() != old || a.pager.turn != nil || a.bodyShift.Peek() != 0 || !old.Dirty() {
		t.Fatal("restoration")
	}
	tt.Compose("zhong", 5)
	tt.Scroll(pt, 170, 0)
	tt.Advance(time.Second)
	if a.doc() != old || !old.Editor.Composing() {
		t.Fatal("switched during composition")
	}
}
func TestColdTurnAndShortcut(t *testing.T) {
	a := demo(true)
	a.Manual = true
	now := time.Now()
	a.space().Path = now.Format("2006/01/2006-01-02.md")
	a.doc().Path = a.space().Path
	other := demo(false).space()
	other.Current = nil
	other.Root = t.TempDir()
	other.Path = "new.md"
	if err := os.WriteFile(filepath.Join(other.Root, other.Path), []byte("新文"), 0600); err != nil {
		t.Fatal(err)
	}
	a.Spaces = append(a.Spaces, other)
	q := make(chan func(), 32)
	a.dispatch = func(fn func()) { q <- fn }
	tt := u.NewTester(a.View, 1180, 800)
	defer tt.Close()
	tt.Frame()
	old := a.doc()
	swipe := func() {
		tt.Scroll(u.Point{X: 78, Y: 230}, 170, 0)
		tt.Advance(time.Second)
		if a.doc() != old || a.bodyShift.Peek() != 0 || a.pager.turn == nil {
			t.Fatal("old text missing during open")
		}
	}
	receive := func() {
		select {
		case fn := <-q:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("open timeout")
		}
	}
	swipe()
	tt.Key(u.Cmd, u.KeyJ)
	receive()
	tt.Advance(time.Second)
	if a.doc() != old || a.pager.turn != nil {
		t.Fatal("late result replaced today")
	}
	swipe()
	for other.Current == nil {
		receive()
	}
	tt.Frame()
	tt.Advance(time.Second)
	if a.doc() != other.Current || a.doc().Editor.Text() != "新文" || a.pager.turn != nil {
		t.Fatal("cold switch", a.Active, a.pager.turn)
	}
}

func TestSaveAfterPauseAndDuringWrite(t *testing.T) {
	a := demo(false)
	root := t.TempDir()
	d, err := workspace.Open(root, "test.md", false, true)
	if err != nil {
		t.Fatal(err)
	}
	a.space().Current = d
	a.space().Root = root
	q := make(chan func(), 16)
	a.dispatch = func(fn func()) { q <- fn }
	next := func() {
		select {
		case fn := <-q:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("save timeout")
		}
	}
	d.Editor.Insert("第一")
	a.change(d)
	select {
	case <-q:
		t.Fatal("saved before pause")
	case <-time.After(300 * time.Millisecond):
	}
	next()
	if !d.Writing {
		t.Fatal("save did not start")
	}
	d.Editor.Insert("第二")
	d.First = time.Now().Add(-4 * time.Second)
	a.change(d)
	for d.Dirty() || d.Writing {
		next()
		if d.Failure != nil {
			t.Fatal(d.Failure)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "test.md"))
	if err != nil || strings.TrimSpace(string(data)) != "第一第二" {
		t.Fatalf("%q %v", data, err)
	}
}

func TestInsertTableFromMore(t *testing.T) {
	a := demo(true)
	a.Manual = true
	tt := u.NewTester(a.View, 1180, 800)
	defer tt.Close()
	tt.Frame()
	d := a.doc()
	before := d.Editor.Text()
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("插入表格"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Type("列名")
	out, err := d.Editor.Snapshot()()
	if err != nil || !strings.Contains(out, "| --- |") || !strings.Contains(out, "列名") {
		t.Fatal(err, out)
	}
	d.Editor.Undo()
	d.Editor.Undo()
	if d.Editor.Text() != before {
		t.Fatal("table undo")
	}
}

// Exercise the actual editor -> observer -> timer -> disk path. Never nudge
// the caret, issue Save or send a synthetic change after undo/redo.
func TestHistoryAutosavesWithoutFurtherInput(t *testing.T) {
	for _, kind := range []string{"text", "paragraph"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "note.md")
			const original = "原文\n"
			if err := os.WriteFile(path, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			d, err := workspace.Open(root, "note.md", false, false)
			if err != nil {
				t.Fatal(err)
			}
			a := New("")
			a.Spaces = []*workspace.Space{{Root: root, Current: d, Path: d.Path}}
			q := make(chan func(), 16)
			a.dispatch = func(fn func()) { q <- fn }
			d.Editor.Restore(markdown.Position{Anchor: 1, Caret: 1})
			d.Editor.Focus()
			tt := u.NewTester(a.View, 1100, 740)
			defer tt.Close()
			tt.Frame()
			check := func(want string) {
				t.Helper()
				timeout := time.After(5 * time.Second)
				for d.Writing || d.Dirty() {
					select {
					case fn := <-q:
						fn()
					case <-timeout:
						b, _ := os.ReadFile(path)
						t.Fatalf("disk=%q want=%q dirty=%v pending=%v", b, want, d.Dirty(), a.queued[d] != nil)
					}
					if d.Failure != nil {
						t.Fatal(d.Failure)
					}
				}
				b, err := os.ReadFile(path)
				if err != nil || string(b) != want || a.queued[d] != nil || a.status.Peek() != "" {
					t.Fatalf("disk=%q want=%q status=%q err=%v", b, want, a.status.Peek(), err)
				}
				re, err := workspace.Open(root, d.Path, false, false)
				if err != nil || re.Editor.Text() != d.Editor.Text() {
					t.Fatal("reopen mismatch", err)
				}
			}
			edited := "原新增文\n"
			if kind == "text" {
				tt.Type("新增")
			} else {
				tt.Key(0, u.KeyEnter)
				edited = "原\n\n文\n"
			}
			check(edited)
			tt.Key(u.Cmd, u.KeyZ)
			check(original)
			tt.Key(u.Cmd|u.Shift, u.KeyZ)
			check(edited)
			tt.Key(0, u.KeyLeft)
			if d.Dirty() || a.queued[d] != nil {
				t.Fatal("selection scheduled save")
			}
		})
	}
}

func TestPhasedPager(t *testing.T) {
	a := demo(true)
	a.Spaces = append(a.Spaces, demo(false).space())
	now := time.Now()
	send := func(phase u.ScrollPhase, x, y float32) {
		now = now.Add(time.Second)
		a.pager.now = now
		a.pagerScroll(u.ScrollEvent{Precise: true, Phase: phase, DX: x, DY: y}, now)
	}
	for _, c := range []struct {
		x, y float32
		end  u.ScrollPhase
	}{
		{200, 0, u.ScrollCanceled}, {12, 0, u.ScrollEnded}, {0, 200, u.ScrollEnded},
	} {
		send(u.ScrollBegan, 0, 0)
		send(u.ScrollMoved, c.x, c.y)
		send(c.end, 0, 0)
		if a.pager.turn != nil || a.Active != 0 || a.pager.swipe != 0 {
			t.Fatal(c)
		}
	}
	send(u.ScrollBegan, 0, 0)
	send(u.ScrollMoved, 200, 0)
	send(u.ScrollMoved, -195, 0)
	send(u.ScrollEnded, 0, 0)
	if a.pager.turn != nil {
		t.Fatal("reversal")
	}
	send(u.ScrollBegan, 0, 0)
	send(u.ScrollMoved, 200, 0)
	if a.pager.turn != nil || a.pager.swipe == 0 {
		t.Fatal("preview")
	}
	send(u.ScrollEnded, 0, 0)
	turn := a.pager.turn
	a.pagerScroll(u.ScrollEvent{Momentum: true, DX: 200}, now)
	if turn == nil || a.pager.turn != turn {
		t.Fatal("release or momentum")
	}
}

func TestReopenAndCommandHints(t *testing.T) {
	a := New("")
	if a.CanReopen() != (u.Cmd == u.Super) {
		t.Fatal("unregistered shortcut")
	}
	a.registered = true
	if !a.CanReopen() {
		t.Fatal("registered shortcut")
	}
	if u.Cmd == u.Ctrl && commandKey("J") != "Ctrl+J" {
		t.Fatal(commandKey("J"))
	}
}
