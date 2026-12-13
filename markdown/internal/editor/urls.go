package editor

import (
	"net/url"
	"path"
	"strings"
)

func hasURLControlChars(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func extractURIScheme(s string) (string, bool) {
	if len(s) == 0 {
		return "", false
	}
	c0 := s[0]
	if !((c0 >= 'a' && c0 <= 'z') || (c0 >= 'A' && c0 <= 'Z')) {
		return "", false
	}
	i := 1
	for i < len(s) {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.' {
			i++
			continue
		}
		if c == ':' {
			return strings.ToLower(s[:i]), true
		}
		return "", false
	}
	return "", false
}

func safeHTMLURL(s string) bool {
	trimmed := strings.TrimSpace(s)
	if hasURLControlChars(trimmed) {
		return false
	}
	if trimmed == "" {
		return true
	}
	scheme, hasScheme := extractURIScheme(trimmed)
	if !hasScheme {
		return true
	}
	switch scheme {
	case "http", "https", "mailto", "tel":
		return true
	}
	return false
}

func safeLinkURL(s string) bool {
	trimmed := strings.TrimSpace(s)
	return trimmed != "" && safeHTMLURL(trimmed)
}

func safeImageURL(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || hasURLControlChars(trimmed) {
		return false
	}
	scheme, hasScheme := extractURIScheme(trimmed)
	if !hasScheme {
		return true
	}
	return scheme == "http" || scheme == "https"
}

func isWindowsDrivePath(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
		return false
	}
	return s[1] == ':' && (s[2] == '/' || s[2] == '\\')
}

func hasImageFileExt(p string) bool {
	p = strings.ReplaceAll(p, `\`, "/")
	base := path.Base(p)
	ext := strings.ToLower(path.Ext(base))
	if base == "" || base == "." || base == ".." || len(base) <= len(ext) {
		return false
	}
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".svg", ".ico", ".tif", ".tiff", ".avif":
		return true
	default:
		return false
	}
}

func isImageFileExt(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if hasImageFileExt(trimmed) {
		return true
	}
	if decoded, err := url.PathUnescape(trimmed); err == nil && hasImageFileExt(decoded) {
		return true
	}
	clean, _, _ := strings.Cut(trimmed, "#")
	clean, _, _ = strings.Cut(clean, "?")
	if hasImageFileExt(clean) {
		return true
	}
	if decoded, err := url.PathUnescape(clean); err == nil && hasImageFileExt(decoded) {
		return true
	}
	return false
}

// isLocalFileImageURL reports whether s is a local file:/// URL with an empty
// host pointing to an image file (rejecting file://host/..., UNC, and non-image
// targets such as file:///etc/passwd).
func isLocalFileImageURL(s string) bool {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) < 8 || !strings.EqualFold(trimmed[:8], "file:///") || hasURLControlChars(trimmed) {
		return false
	}
	rest := trimmed[7:] // starts with '/'
	if strings.HasPrefix(rest, "//") || strings.HasPrefix(rest, `/\`) {
		return false
	}
	if decoded, err := url.PathUnescape(rest); err == nil {
		if hasURLControlChars(decoded) || strings.HasPrefix(decoded, "//") || strings.HasPrefix(decoded, `\\`) || strings.HasPrefix(decoded, `/\`) {
			return false
		}
	}
	return isImageFileExt(rest)
}

// isWindowsImagePath reports whether s is a Windows drive-letter absolute image
// path (e.g. C:\dir\图-1.png or C:/dir/图-1.png), rejecting NTFS alternate data
// streams and non-image targets.
func isWindowsImagePath(s string) bool {
	trimmed := strings.TrimSpace(s)
	if !isWindowsDrivePath(trimmed) || hasURLControlChars(trimmed) {
		return false
	}
	if strings.Contains(trimmed[2:], ":") {
		return false
	}
	return isImageFileExt(trimmed)
}

// validImportedImageSrc reports whether src may be imported into the document
// model and round-tripped in Markdown as an image URL. HTML/PDF exports still
// apply the stricter safeImageURL / safeLinkURL filters so file:// never leaks.
func validImportedImageSrc(src string) bool {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" || hasURLControlChars(trimmed) {
		return false
	}
	// Reject UNC, device, and leading-backslash paths (//server/..., \\server\...,
	// or CommonMark-unescaped \server\...).
	if strings.HasPrefix(trimmed, `\`) || strings.HasPrefix(trimmed, "//") {
		return false
	}
	if isWindowsImagePath(trimmed) || isLocalFileImageURL(trimmed) {
		return true
	}
	return safeImageURL(trimmed)
}
