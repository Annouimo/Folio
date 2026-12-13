package editor

import (
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
)

var popoverTransition = mygostyle.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 110 * time.Millisecond, Ease: ui.EaseOut}, Position: true, Size: true, Colors: true, Opacity: true, Pose: true}), mygostyle.Enter(mygostyle.Opacity(0.9)))

func slidingPill(match any, fill mygostyle.Color, radius float32) {
	ui.Box().Key("active-pill").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Top(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Radius(radius), mygostyle.Background(fill), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 95 * time.Millisecond, Ease: ui.EaseOut}, Position: true, Size: true, Colors: true, Shadow: true, Match: match})).PassThrough(true)

}

// popover styles a floating panel : a hairline, radius 6, a
// soft drop, and smooth position/size/enter transitions.
func (e *Editor) popover(el ui.Element) ui.Element {
	return el.Style(mygostyle.Background(e.page.Popover)).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Border)).Style(mygostyle.Radius(6)).Style(mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: 0, Color: mygostyle.Palette.Text.Alpha(.12)})).Style(popoverTransition).KeepFocus()
}

// menuRow is a 32 tall row: an 18 icon, the label, an optional hint.
func (e *Editor) menuRow(key string, icon *ui.SVG, iconColor mygostyle.Color, label, hint string, on bool) ui.Element {
	row := ui.ButtonBase().Key(key).Style(mygostyle.Height(32), mygostyle.Padding(0, 8, 0, 8), mygostyle.Radius(4), mygostyle.Cursor(mygostyle.CursorPointer)).KeepFocus().Label(label)
	row.Style(mygostyle.Hover(mygostyle.Background(e.page.Hover)))
	if on {
		row.Style(mygostyle.Background(e.page.Hover))
	}
	row.Children(func() {
		ui.Row().Style(mygostyle.Grow(1), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Icon(icon).Style(mygostyle.FontSize(18), mygostyle.TextColor(iconColor))
			ui.Text(label).Style(mygostyle.FontSize(14), mygostyle.TextColor(mygostyle.Palette.Text), mygostyle.Grow(1), mygostyle.NoWrap(true))
			switch hint {
			case "":
			case "›":
				ui.Icon(iconChevronRight).Style(mygostyle.FontSize(14), mygostyle.TextColor(e.page.Caption))
			default:
				ui.Text(hint).Style(mygostyle.FontSize(12), mygostyle.TextColor(e.page.Caption), mygostyle.NoWrap(true))
			}
		})
	})
	return row
}

// menuSeparator is a hairline between groups of rows.
func menuSeparator() {
	ui.Box().Style(mygostyle.Height(1), mygostyle.Margin(4, 0), mygostyle.Background(mygostyle.Palette.Border))
}

func placeMenu(anchor ui.Rect, w, h, gap, windowW, windowH float32) (x, y, maxH float32) {
	const margin = 8
	const minSideH = 180
	windowLimit := max(48, windowH-2*margin)
	x = max(margin, min(anchor.X, windowW-w-12))
	below := anchor.Y + anchor.H + gap
	roomBelow := windowH - margin - below
	roomAbove := anchor.Y - gap - margin
	switch {
	case min(h, windowLimit) <= roomBelow:
		maxH = min(windowLimit, roomBelow)
		y = below
	case min(h, windowLimit) <= roomAbove:
		maxH = min(windowLimit, roomAbove)
		shownH := min(h, maxH)
		y = anchor.Y - shownH - gap
	case max(roomAbove, roomBelow) >= minSideH:
		if roomAbove > roomBelow {
			maxH = min(windowLimit, roomAbove)
			shownH := min(h, maxH)
			y = max(margin, anchor.Y-shownH-gap)
		} else {
			maxH = min(windowLimit, roomBelow)
			y = below
		}
	default:
		maxH = windowLimit
		shownH := min(h, maxH)
		if roomAbove > roomBelow {
			y = max(margin, anchor.Y-shownH-gap)
		} else {
			y = min(below, windowH-margin-shownH)
		}
		y = max(margin, min(y, windowH-margin-shownH))
	}
	return x, y, maxH
}

func markButton(pg Page, key string, icon *ui.SVG, tip string, on bool) ui.Element {
	label := strings.SplitN(tip, " ", 2)[0]
	label = strings.SplitN(label, "\n", 2)[0]
	b := ui.ButtonBase().Key(key).Style(mygostyle.Width(24), mygostyle.Height(24)).Style(mygostyle.Radius(4), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Cursor(mygostyle.CursorPointer)).Label(label).Tooltip(tip).KeepFocus()
	color := pg.CodeText
	switch {
	case on:
		b.Style(mygostyle.Background(pg.TurnActive))
		color = pg.Marker
	default:
		b.Style(mygostyle.Hover(mygostyle.Background(pg.Hover)))
	}
	b.Children(func() {
		ui.Icon(icon).Style(mygostyle.FontSize(18), mygostyle.TextColor(color))
	})
	return b
}
