package rest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime"
	"strings"
	"unicode/utf8"
)

// Format makes a response body readable. It reports ok == false when the body
// is not text, in which case text is empty. JSON is re-indented with two
// spaces; a body that does not parse as JSON is returned unchanged. An empty
// or unparseable content type is treated as text when the bytes are valid
// UTF-8.
func Format(contentType string, body []byte) (text string, ok bool) {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mt = ""
	}
	if mt != "" && !textLike(mt) {
		return "", false
	}
	if !utf8.Valid(body) {
		return "", false
	}
	if isJSON(mt) {
		var out bytes.Buffer
		if json.Indent(&out, body, "", "  ") == nil {
			return out.String(), true
		}
	}
	return string(body), true
}

func isJSON(mt string) bool {
	return mt == "application/json" || strings.HasSuffix(mt, "+json")
}

func textLike(mt string) bool {
	switch {
	case strings.HasPrefix(mt, "text/"), isJSON(mt), strings.HasSuffix(mt, "+xml"):
		return true
	}
	switch mt {
	case "application/xml", "application/javascript",
		"application/x-www-form-urlencoded", "application/x-ndjson":
		return true
	}
	return false
}

// Sanitize makes s safe to print in a terminal. Printable characters, newline
// and tab are kept; other control characters (C0, DEL and C1) and bytes that
// are not valid UTF-8 are replaced with \xNN.
func Sanitize(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r < 0x20 || (r >= 0x7f && r <= 0x9f):
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}
