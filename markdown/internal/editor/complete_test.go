package editor

import (
	"strings"
	"testing"
)

func TestReadingMinutes(t *testing.T) {
	if readingMinutes("") != 1 || readingMinutes(strings.Repeat("字", 800)) != 2 || readingMinutes(strings.Repeat("word ", 400)+strings.Repeat("字", 400)) != 3 {
		t.Fatal(readingMinutes(strings.Repeat("字", 800)))
	}
}
