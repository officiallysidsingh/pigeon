package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// readLiteral is the value s stands for: what it says when it is JSON,
// with its numbers kept as written, and otherwise the text s itself.
func readLiteral(s string) any {
	if v, err := decodeJSON([]byte(s)); err == nil {
		return v
	}
	return s
}

// decodeJSON reads b, which must hold one JSON value and nothing else.
// Numbers are kept as written, as json.Number.
func decodeJSON(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("more than one JSON value")
	}
	return v, nil
}

// LiteralOf is text as the value of a check: as it is, or in the quotes of
// JSON when it is empty or would be read as something else.
func LiteralOf(text string) string {
	if v, ok := readLiteral(text).(string); ok && v == text && text != "" {
		return text
	}
	return compactJSON(text)
}

// QuoteJSON writes text as JSON does.
func QuoteJSON(text string) string { return compactJSON(text) }

// compactJSON writes a value decodeJSON read, on one line.
func compactJSON(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // what came from JSON always encodes
	return strings.TrimSuffix(b.String(), "\n")
}

// plainText is v as text: a text without its quotes, and anything else as
// JSON writes it.
func plainText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return compactJSON(v)
}

// mapLiteral is a copy of v with f applied to every text, name and number
// in it, and whether that changed anything. A number f changes is text.
func mapLiteral(v any, f func(string) string) (out any, changed bool) {
	switch v := v.(type) {
	case string:
		s := f(v)
		return s, s != v
	case json.Number:
		if s := f(v.String()); s != v.String() {
			return s, true
		}
	case []any:
		list := make([]any, len(v))
		for i, item := range v {
			var c bool
			list[i], c = mapLiteral(item, f)
			changed = changed || c
		}
		return list, changed
	case map[string]any:
		return mapObject(v, f)
	}
	return v, false
}

func mapObject(v map[string]any, f func(string) string) (out any, changed bool) {
	m := make(map[string]any, len(v))
	for k, item := range v {
		name := f(k)
		value, c := mapLiteral(item, f)
		m[name] = value
		changed = changed || c || name != k
	}
	return m, changed
}

// sameValue reports whether a and b, as decodeJSON reads them, are the
// same: numbers by their size, objects whatever the order of their names.
func sameValue(a, b any) bool {
	switch a := a.(type) {
	case json.Number:
		n, ok := b.(json.Number)
		return ok && compareNumbers(a, n) == 0
	case []any:
		l, ok := b.([]any)
		return ok && slices.EqualFunc(a, l, sameValue)
	case map[string]any:
		m, ok := b.(map[string]any)
		return ok && sameObject(a, m)
	}
	switch b.(type) {
	case []any, map[string]any:
		return false // not to be compared with ==
	}
	return a == b
}

func sameObject(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || !sameValue(v, w) {
			return false
		}
	}
	return true
}

var errSize = errors.New("write a size as 2048, 2KiB or 1.5MiB")

// sizePattern matches a size: a number and a unit, which is bytes when
// there is none.
var sizePattern = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?) *(B|KiB|MiB)?$`)

// ParseSize reads a number of bytes, written as such or with one of the
// units FormatSize uses.
func ParseSize(s string) (int64, error) {
	m := sizePattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, errSize
	}
	n, err := strconv.ParseFloat(m[1], 64)
	n *= map[string]float64{"": 1, "B": 1, "KiB": 1 << 10, "MiB": 1 << 20}[m[2]]
	if err != nil || n >= math.MaxInt64 {
		return 0, errSize
	}
	return int64(math.Round(n)), nil
}
