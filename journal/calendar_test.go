package journal

import (
	"testing"
	"time"
)

func TestDates(t *testing.T) {
	for _, p := range []string{"2026/02/2026-02-29.md", "2026/02/2026-03-01.md", "foo", "2026/2/2026-02-03.md", "2026/12/2026-12-01.MD"} {
		if _, ok := Parse(p); ok {
			t.Fatal(p)
		}
	}
	d, ok := Parse("2024/02/2024-02-29.md")
	if !ok {
		t.Fatal(d)
	}
	s, i := Expand("{{date}} {{year}}/{{month}}/{{day}} {{weekday}} {{time}} {{cursor}}{{unknown}}", d, time.Date(2026, 1, 2, 7, 5, 0, 0, time.Local))
	if s != "2024-02-29 2024/02/29 星期四 07:05 {{unknown}}" || s[i:] != "{{unknown}}" {
		t.Fatal(s, i)
	}
}
