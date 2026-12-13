package document

import (
	"testing"
)

func TestValidateRejectsBadAnnotations(t *testing.T) {
	for _, style := range []string{
		`{"annotation":"scribble"}`,
		`{"annotationColor":"red"}`,
		`{"annotation":"wavy","annotationColor":"pink"}`,
	} {
		text := `{"format":"folio","version":7,"blocks":[{"id":"p","kind":"paragraph","runs":[{"text":"x","style":` + style + `}]}]}`
		if _, err := Decode(text); err == nil {
			t.Fatal("accepted", style)
		}
	}
}
