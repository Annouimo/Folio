package editor

import "time"

// Only text or caret changes restart the clock. Hover and scrolling do not.
// A zero delay means the caret is steady and requires no further wakeups.
type caretBlink struct {
	start    time.Time
	revision uint64
	position int
}

func (b *caretBlink) frame(now time.Time, revision uint64, position int) (bool, time.Duration) {
	const interval = 530 * time.Millisecond
	const idle = 12 * time.Second
	if b.start.IsZero() || b.revision != revision || b.position != position {
		*b = caretBlink{now, revision, position}
	}
	elapsed := now.Sub(b.start)
	if elapsed >= idle {
		return true, 0
	}
	if elapsed < time.Second {
		return true, time.Second - elapsed
	}
	phase := elapsed - time.Second
	return phase/interval%2 == 1, min(interval-phase%interval, idle-elapsed)
}
