package rest_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/rest"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		name, ctype, body string
		want              string
		ok                bool
	}{
		{"json indented", "application/json", `{"a":1,"b":[1,2]}`, "{\n  \"a\": 1,\n  \"b\": [\n    1,\n    2\n  ]\n}", true},
		{"json with charset", "application/json; charset=utf-8", `[1]`, "[\n  1\n]", true},
		{"plus json", "application/problem+json", `{"a":1}`, "{\n  \"a\": 1\n}", true},
		{"json invalid unchanged", "application/json", `{oops`, `{oops`, true},
		{"text plain", "text/plain", "hello", "hello", true},
		{"text html", "text/html; charset=utf-8", "<p>x</p>", "<p>x</p>", true},
		{"xml", "application/xml", "<a/>", "<a/>", true},
		{"plus xml", "application/atom+xml", "<a/>", "<a/>", true},
		{"javascript", "application/javascript", "var a;", "var a;", true},
		{"form", "application/x-www-form-urlencoded", "a=1&b=2", "a=1&b=2", true},
		{"ndjson", "application/x-ndjson", "{}\n{}", "{}\n{}", true},
		{"binary type", "application/octet-stream", "abc", "", false},
		{"image", "image/png", "abc", "", false},
		{"invalid utf8 text", "text/plain", "a\xffb", "", false},
		{"invalid utf8 json", "application/json", "{\"a\":\"\xff\"}", "", false},
		{"empty type valid utf8", "", "plain", "plain", true},
		{"empty type invalid utf8", "", "\xff", "", false},
		{"unparseable type valid utf8", "a/b;;;=", "plain", "plain", true},
		{"unparseable type invalid utf8", "a/b;;;=", "\xff", "", false},
		{"empty body", "application/json", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := rest.Format(tt.ctype, []byte(tt.body))
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestSanitizeNeutralisesEscapes(t *testing.T) {
	require.Equal(t, `\x1b[2Jhi`+"\n\t", rest.Sanitize("\x1b[2Jhi\n\t"))
	require.Equal(t, `a\x07b\x9bc`, rest.Sanitize("a\x07b\u009bc"))
}

func TestSanitize(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"printable unicode untouched", "héllo wörld 日本語 \U0001F600", "héllo wörld 日本語 \U0001F600"},
		{"carriage return", "a\r\nb", `a\x0d` + "\nb"},
		{"nul", "a\x00b", `a\x00b`},
		{"del", "a\x7fb", `a\x7fb`},
		{"c1 start", "\u0080", `\x80`},
		{"c1 end", "\u009f", `\x9f`},
		{"nbsp untouched", " ", " "},
		{"invalid utf8", "a\xffb\xc3", `a\xffb\xc3`},
		{"lower case hex", "\x1f", `\x1f`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, rest.Sanitize(tt.in))
		})
	}
}
