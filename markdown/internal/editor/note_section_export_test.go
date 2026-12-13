package editor

import (
	"strings"
)

func noteSectionPrintText(items []PrintText) string {
	var text strings.Builder
	for _, item := range items {
		text.WriteString(item.Text)
	}
	return text.String()
}
