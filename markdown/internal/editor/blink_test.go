package editor

import (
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
