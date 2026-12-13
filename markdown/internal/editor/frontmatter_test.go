package editor

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestFrontmatterYAMLHighlightURLNotKey(t *testing.T) {
	pg := pageOf(Page{}, ui.LightTheme())
	src := "name: demo\nlinks:\n  - https://example.com/a:b\n"
	spans := codeSpansFor("fm-url", "yaml", src, pg, nil)

	var got strings.Builder
	hasKey := func(sub string, want s.Color) bool {
		for _, sp := range spans {
			if strings.Contains(sp.Text, sub) && s.Resolve(sp.Style).TextColor() == want {
				return true
			}
		}
		return false
	}
	for _, sp := range spans {
		got.WriteString(sp.Text)
	}
	if got.String() != src {
		t.Fatalf("spans altered text: got %q want %q", got.String(), src)
	}
	if !hasKey("name", pg.Tokens.Type) {
		t.Fatalf("expected 'name' highlighted as key: %+v", spans)
	}
	if hasKey("https", pg.Tokens.Type) {
		t.Fatalf("URL scheme 'https' was misclassified as YAML key: %+v", spans)
	}
}
