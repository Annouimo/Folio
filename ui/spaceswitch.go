package ui

// Adapted from ArcMD b0e9c68 internal/app/spaceswitch.go (see markdown/licenses).
// 侧栏单独平移，正文和顶栏不参与逐帧重建。松手确定目标前不改变文档。

import (
	"github.com/Annouimo/Folio/journal"
	"github.com/Annouimo/Folio/workspace"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	pagerOmega = 2 * math.Pi / 0.4

	swipeDecide = 6

	swipeLift = 80 * time.Millisecond

	swipeSampleSpan = 80 * time.Millisecond
)

const (
	axisNone = iota
	axisUndecided
	axisHorizontal
	axisVertical

	axisDone
)

type pagerSpring struct {
	index  int
	start  time.Time
	x0, v0 float64
}

func (s pagerSpring) offset(at time.Time) float64 {
	t := max(0, at.Sub(s.start).Seconds())
	return (s.x0 + (s.v0+pagerOmega*s.x0)*t) * math.Exp(-pagerOmega*t)
}

type swipeSample struct {
	at time.Time
	dx float32
}

// Only one editor is mounted. Keep the current page intact during disk I/O.
// The path, word count, focus and input target change together at the seam.
type pageTurn struct {
	target, step, opening int
	from                  float64
	start                 time.Time
	incoming, ready       bool
}
type pager struct {
	turn            *pageTurn
	now             time.Time
	queued, reduced bool

	swipe            float32
	axis             int
	sx, sy           float32
	travel           float32
	samples          []swipeSample
	last             time.Time
	momentum, phased bool
	spring           *pagerSpring

	velocity float64
}

func (p *pager) moving() bool { return p.swipe != 0 || p.spring != nil }

func (p *pager) pageWidth() float64 {
	return rail
}

func (a *App) pagerSettle(index int, from float64) {
	p := &a.pager
	x0 := -(from - float64(index)) * p.pageWidth()
	v0 := -p.velocity * x0
	p.velocity = 0
	if a.pager.reduced || math.Abs(x0) < 0.25 {
		p.spring = nil
		return
	}
	start := p.now
	p.spring = &pagerSpring{index: index, start: start, x0: x0, v0: v0}
}
func (a *App) pagerScroll(ev ui.ScrollEvent, now time.Time) bool {
	p := &a.pager
	if p.phased && ev.Momentum {
		return p.axis == axisDone || p.axis == axisHorizontal
	}
	switch ev.Phase {
	case ui.ScrollBegan:
		if p.axis == axisHorizontal {
			p.swipe = 0
		}
		p.phased, p.axis, p.sx, p.sy = true, axisUndecided, 0, 0
	case ui.ScrollCanceled, ui.ScrollEnded:
		if !p.phased || p.axis != axisHorizontal {
			p.axis = axisVertical
			return false
		}
		if ev.Phase == ui.ScrollCanceled {
			p.axis, p.swipe, p.spring = axisDone, 0, nil
		} else {
			a.trackSwipe(ev.DX, now)
			a.endSwipe()
		}
		return true
	case ui.ScrollMoved:
		if !p.phased || p.axis == axisDone {
			return false
		}
	default:
		fresh := p.phased || p.axis == axisNone || now.Sub(p.last) > swipeLift || !ev.Momentum && p.momentum
		p.phased = false
		if fresh {
			if p.axis == axisHorizontal {
				a.endSwipe()
			}
			if ev.Momentum {
				p.axis = axisNone
				return false
			}
			p.axis, p.sx, p.sy = axisUndecided, 0, 0
		}
	}
	p.last, p.momentum = now, ev.Momentum
	switch p.axis {
	case axisHorizontal:
		if ev.Momentum {

			a.endSwipe()
			p.axis = axisDone
			return true
		}
		a.trackSwipe(ev.DX, now)
		return true
	case axisDone:
		return true
	case axisUndecided:
		if !ev.Precise || ev.Momentum {
			p.axis = axisVertical // a mouse wheel scrolls
			return false
		}
		p.sx += ev.DX
		p.sy += ev.DY
		if max(abs32(p.sx), abs32(p.sy)) <= swipeDecide {
			return false
		}
		if abs32(p.sx) > abs32(p.sy)*1.2 && len(a.Spaces) > 1 {
			a.interruptTurn()
			p.axis = axisHorizontal
			p.travel, p.samples, p.velocity, p.spring = 0, p.samples[:0], 0, nil
			a.trackSwipe(p.sx, now)
			return true
		}
		p.axis = axisVertical
	}
	return false
}

func (a *App) trackSwipe(dx float32, at time.Time) {
	p := &a.pager
	p.travel += dx
	p.samples = append(p.samples, swipeSample{at, dx})
	for len(p.samples) > 0 && at.Sub(p.samples[0].at) > swipeSampleSpan {
		p.samples = p.samples[1:]
	}
	idx := a.Active
	first, last := float64(-idx), float64(len(a.Spaces)-1-idx)
	pages := min(1, max(-1, float64(p.travel)/p.pageWidth()))
	band := func(x float64) float64 { return 1 - 1/(x*0.55+1) }
	if pages < first {
		pages = first - band(first-pages)*0.5
	}
	if pages > last {
		pages = last + band(pages-last)*0.5
	}
	p.swipe = float32(pages)
	if p.swipe == 0 {
		p.swipe = 1e-6 // still under the fingers
	}
}

func (a *App) endSwipe() {
	p := &a.pager
	if p.axis != axisHorizontal {
		return
	}
	p.axis = axisDone
	pages := float64(p.swipe)
	var moved float32
	for _, s := range p.samples {
		moved += s.dx
	}
	var velocity float64
	if n := len(p.samples); n > 1 {
		if span := p.samples[n-1].at.Sub(p.samples[0].at).Seconds(); span > 0.004 {
			velocity = float64(moved) / span / p.pageWidth()
		}
	}
	idx := a.Active
	step := 0
	switch {
	case math.Abs(velocity) > 0.8:
		step = int(math.Copysign(1, velocity))
	case math.Abs(pages) > 0.5:
		step = int(math.Copysign(1, pages))
	}
	if idx+step < 0 || idx+step >= len(a.Spaces) {
		step = 0
	}
	if remaining := float64(step) - pages; math.Abs(remaining) > 0.001 {
		p.velocity = max(-4, min(12, velocity/remaining))
	}
	if step*int(math.Copysign(1, pages)) < 0 || !a.available() {
		step = 0
	}
	p.swipe = 0
	if step != 0 {
		a.beginTurn(idx+step, step, float64(idx)+pages)
		return
	}
	a.pagerSettle(a.Active, float64(idx)+pages)
}
func (a *App) animate(c *ui.Context) {
	p := &a.pager
	p.now = c.Now()
	p.reduced = c.Preferences().ReduceMotion
	if !p.phased && p.axis == axisHorizontal && p.now.Sub(p.last) >= swipeLift {
		a.endSwipe()
	}
	a.advanceTurn()
	x := -p.swipe * rail
	if t := p.turn; t != nil && !t.incoming {
		x = -float32(t.from-float64(a.Active)) * rail
	}
	if sp := p.spring; sp != nil {
		x = float32(sp.offset(p.now))
		if sp.index != a.Active || abs32(x) < .25 || p.reduced {
			p.spring = nil
			x = 0
		}
	}
	if p.reduced {
		x = 0
	}
	a.offset.Set(x)
	if (p.spring != nil || !p.phased && p.moving() || p.turn != nil && !p.turn.start.IsZero()) && !p.queued {
		p.queued = true
		c.After(time.Second/60, func() { p.queued = false; a.animate(c) })
	}
}
func (a *App) strip() {
	c := ui.Current()
	idx := a.Active
	ui.Box().Style(style.Width(rail), style.Height(style.Fill), style.NoShrink(true), style.Overflow(style.Clip)).OnScroll(func(ev ui.ScrollEvent) bool {
		if a.panel != "" || !a.available() {
			return false
		}
		a.pager.reduced = c.Preferences().ReduceMotion
		a.pager.now = c.Now()
		if !a.pagerScroll(ev, c.Now()) {
			return false
		}
		a.animate(c)
		return true
	}).Children(func() {
		page := func(by int, b *App) {
			ui.Column().Style(style.Position(style.Absolute), style.Width(rail), style.Height(style.Fill), style.Left(func() float32 { return float32(by*rail) + a.offset.Get() })).Children(b.side)
		}
		page(0, a)
		ui.DynamicOn(func() int {
			x := a.offset.Get()
			if x < 0 {
				return 1
			}
			if x > 0 {
				return -1
			}
			return 0
		}, func(by int) {
			i := idx + by
			if by == 0 || i < 0 || i >= len(a.Spaces) {
				return
			}
			w := a.Spaces[i]
			b := New("")
			b.height = a.height
			b.Settings = a.Settings
			b.Active = i
			b.p = a.p
			b.entries = a.previews[w]
			b.months = a.months
			b.restoreSidebar(w)
			page(by, b)
			// 过渡期间预览只绘制，不接收点击或文件操作。
			ui.Box().Style(style.Position(style.Absolute), style.Width(rail), style.Height(style.Fill)).OnClick(func() {})
		})
	})
}
func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// 快捷键与弹窗优先于尚未松手的横滑。
func (a *App) stopPaging() {
	a.interruptTurn()
	if a.pager.moving() {
		a.pager.axis = axisDone
		a.pager.swipe = 0
		a.pager.spring = nil
		a.offset.Set(0)
	}
}

func (a *App) interruptTurn() {
	if a.pager.turn != nil {
		a.pager.turn = nil
		a.bodyShift.Set(0)
		a.offset.Set(0)
	}
}

func (a *App) beginTurn(target, step int, from float64) {
	p := &a.pager
	w := a.Spaces[target]
	t := &pageTurn{target: target, step: step, opening: a.opening, from: from, start: p.now}
	p.turn = t
	path := w.Path
	if path == "" && w.Journal {
		path = journal.Path(time.Now())
	}
	if w.Current == nil && path != "" && a.dispatch != nil {
		t.start = time.Time{}
		go func() {
			d, err := workspace.Open(w.Root, path, w.Journal, false)
			a.post(func() {
				if p.turn != t {
					return
				}
				if err != nil || a.opening != t.opening || target >= len(a.Spaces) || a.Spaces[target] != w || w.Current != nil || !a.available() {
					a.interruptTurn()
					if err != nil {
						a.warn(err)
					}
					return
				}
				if d.Disk.Exists {
					d.Editor.Restore(w.Position)
				}
				w.Current, w.Path = d, path
				// The next UI frame supplies the clock, even after a slow open.
				t.start = time.Time{}
				t.ready = true
				a.redraw()
			})
		}()
		return
	}
	a.advanceTurn()
}

func (a *App) advanceTurn() {
	p := &a.pager
	t := p.turn
	if t == nil || t.start.IsZero() {
		return
	}
	if a.opening != t.opening || a.panel != "" {
		a.interruptTurn()
		return
	}
	elapsed := p.now.Sub(t.start)
	const seam = 80 * time.Millisecond
	const total = 180 * time.Millisecond
	if !p.reduced && elapsed < seam {
		a.bodyShift.Set(-float32(t.step) * float32(elapsed) / float32(seam))
		return
	}
	if !t.incoming {
		if !a.available() {
			a.interruptTurn()
			return
		}
		t.incoming = true
		a.activate(t.target)
		t.opening = a.opening
		a.pagerSettle(a.Active, t.from)
	}
	if p.reduced || elapsed >= total {
		p.turn = nil
		a.bodyShift.Set(0)
		return
	}
	f := float32(total-elapsed) / float32(total-seam)
	a.bodyShift.Set(float32(t.step) * f * f)
}
