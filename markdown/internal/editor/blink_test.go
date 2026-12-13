package editor

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestCaretRestAndResume(t *testing.T) {
	var b caretBlink
	start := time.Unix(100, 0)
	check := func(ms int, rev uint64, pos int, want bool, delay time.Duration) {
		t.Helper()
		got, next := b.frame(start.Add(time.Duration(ms)*time.Millisecond), rev, pos)
		if got != want || next != delay {
			t.Fatalf("%d ms: got %v, %v, want %v, %v", ms, got, next, want, delay)
		}
	}
	check(0, 1, 0, true, time.Second)
	check(1000, 1, 0, false, 530*time.Millisecond)
	check(1530, 1, 0, true, 530*time.Millisecond)
	check(11999, 1, 0, false, time.Millisecond)
	check(12000, 1, 0, true, 0)
	check(50000, 1, 0, true, 0)
	check(51000, 1, 1, true, time.Second)
	check(64000, 1, 1, true, 0)
	check(65000, 2, 1, true, time.Second)
}

func TestCaretSchedulingInWindow(t *testing.T) {
	e, tt := newTester("正在写作")
	defer tt.Close()
	focus(e, tt)
	tt.Advance(14 * time.Second)
	checkRest := func(label string) {
		t.Helper()
		before := tt.Stats().Frames
		tt.Advance(5 * time.Second)
		// Advance always supplies one final frame even with no timers.
		if n := tt.Stats().Frames - before; n > 2 {
			t.Fatalf("%s: %d frames", label, n)
		}
	}
	checkRest("idle")
	start := e.blink.start
	tt.MoveTo(ui.Point{X: 220, Y: 120})
	tt.Advance(time.Second)
	if e.blink.start != start {
		t.Fatal("hover restarted blink")
	}
	checkRest("hover")
	tt.Type("新")
	tt.Advance(time.Second)
	if !e.blink.start.After(start) {
		t.Fatal("typing did not restart blink")
	}
	tt.Key(0, ui.KeyLeft)
	tt.Advance(time.Second)
	if e.blink.position != e.Caret {
		t.Fatal("movement did not update blink")
	}
	e.SetSelection(0, 2)
	tt.Frame()
	tt.Advance(time.Second)
	checkRest("range")
	e.SetSelection(1, 1)
	tt.Frame()
	tt.SetFocused(false)
	tt.Advance(time.Second)
	checkRest("unfocused")
	tt.SetFocused(true)
	tt.Type("隐")
	tt.SetWindowHidden(true)
	tt.Advance(time.Second)
	checkRest("hidden")
}
