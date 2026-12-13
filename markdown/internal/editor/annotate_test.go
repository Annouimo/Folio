package editor

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// clickAt presses and lets go at a document position.
func clickAt(e *Editor, tt *ui.Tester, at int) {
	r, _, _ := e.BoundsForRange(ui.TextInputRange{Start: at, End: at})
	b, _ := tt.Find("文档")
	x, y := b.X+r.X+2, b.Y+r.Y+r.H/2
	// Apart from the last click, so it is not a double click.
	tt.Advance(time.Second)
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.Release(ui.Point{X: x, Y: y})
	tt.Frame()
}

func TestReadOnlyTypingSaysWhy(t *testing.T) {
	e, tt := newTester("Locked")
	focus(e, tt)
	e.SetReadOnly(true)
	e.Focus()
	tt.Frame()
	tt.Type("x")
	tt.Frame()
	if e.Text() != "Locked" || e.refusedAt.IsZero() {
		t.Fatal("no notice", e.Text(), e.refusedAt)
	}
	tt.Advance(readOnlyHold + readOnlyFade)
	tt.Frame()
	tt.Frame()
	if !e.refusedAt.IsZero() {
		t.Fatal("notice stayed")
	}
	// Unlocked, typing works and says nothing.
	e.SetReadOnly(false)
	tt.Type("!")
	tt.Frame()
	if e.Text() != "Locked!" && e.Text() != "!Locked" || !e.refusedAt.IsZero() {
		t.Fatal("unlocked", e.Text(), e.refusedAt)
	}
}
