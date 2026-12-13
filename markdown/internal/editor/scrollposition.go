package editor

import (
	"github.com/Annouimo/Folio/markdown/internal/uistate"
	"github.com/egoist/mygo/ui"
	"time"
)

type scrollPosition = uistate.ScrollPosition

// The native scroll state publishes after presentation. While the writing
// surface draws, use the offset its scroll container has already applied to
// its geometry. This also anchors any rows shaped during that draw to the
// viewport that requested them.
type documentScroll struct {
	scrollPosition
	drawingIn ui.Element
	paintY    float32
}

func (s *documentScroll) Y() float32 {
	if s.drawingIn.Valid() {
		return s.paintY
	}
	return s.scrollPosition.Y()
}

// 在 macOS 使用系统滚动条偏好。隐藏时保留鼠标悬停与拖拽反馈，
// 仅在滚动结束时安排淡出，离开文档即取消计时。
var permanentBars = func() bool { return false }

func folioBars(c *ui.Context, scroll ui.Element, state *ui.ScrollState) {
	if permanentBars() {
		scroll.KeepScrollbars(true)
		return
	}
	ink := c.Theme().TextMuted
	paint := func(alpha float32) {
		scroll.ScrollbarStyle(ui.ScrollbarStyle{Thumb: ink.Alpha(.52 * alpha), Hover: ink.Alpha(.72), Active: ink})
		scroll.KeepScrollbars(alpha > 0)
	}
	paint(0)
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.Watch(state.Y, func(y, prev float32) {
		if y == prev {
			return
		}
		if cancel != nil {
			cancel()
		}
		paint(1)
		steps := 6
		if c.Preferences().ReduceMotion {
			steps = 1
		}
		var fade func()
		fade = func() {
			steps--
			paint(float32(steps) / 6)
			if steps > 0 {
				cancel = c.After(30*time.Millisecond, fade)
			}
		}
		cancel = c.After(650*time.Millisecond, fade)
	})
}
