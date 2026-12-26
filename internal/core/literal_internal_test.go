package core

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func num(s string) json.Number { return json.Number(s) }

func TestReadLiteral(t *testing.T) {
	cases := []struct {
		in   string
		want any
	}{
		{"5", num("5")}, {`"5"`, "5"}, {"pending", "pending"}, {"null", nil}, {"true", true},
		{`[1,"a"]`, []any{num("1"), "a"}}, {`{"a":1.50}`, map[string]any{"a": num("1.50")}},
		{"5 5", "5 5"}, {"0x10", "0x10"}, {"1234567890123456789", num("1234567890123456789")},
		{"", ""}, {`"open`, `"open`}, {"[1", "[1"},
	}
	for _, c := range cases {
		require.Equal(t, c.want, readLiteral(c.in), c.in)
	}
}

func TestLiteralOfReadsBackAsTheText(t *testing.T) {
	for in, want := range map[string]string{"pending": "pending", "5": `"5"`, "": `""`, `"q"`: `"\"q\""`, "a<b": "a<b", "null": `"null"`} {
		require.Equal(t, want, LiteralOf(in), in)
		require.Equal(t, in, readLiteral(LiteralOf(in)))
	}
}

func TestQuoteJSON(t *testing.T) { require.Equal(t, `"a<\"5"`, QuoteJSON(`a<"5`)) }

func TestCompareNumbers(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"9007199254740993", "9007199254740992", 1}, {"1", "1.0", 0}, {"1", "10e-1", 0}, {"-0", "0", 0},
		{"0.00", "0e5", 0}, {"-1", "1", -1}, {"1", "-1", 1}, {"-2", "-1", -1}, {"0", "0.1", -1}, {"0", "-0.1", 1},
		{"100", "99", 1}, {"12", "123", -1}, {"0.05", "0.5", -1}, {"1.5E+2", "150", 0}, {"120", "12", 1},
	}
	for _, c := range cases {
		require.Equal(t, c.want, compareNumbers(num(c.a), num(c.b)), "%s %s", c.a, c.b)
		require.Equal(t, -c.want, compareNumbers(num(c.b), num(c.a)), "%s %s", c.b, c.a)
	}
}

func TestCompareNumbersOfAnySizeIsQuick(t *testing.T) {
	start := time.Now()
	require.Equal(t, 1, compareNumbers("1e999999999", "1"))
	require.Equal(t, -1, compareNumbers("1e-99999999999999999999", "1"))
	require.Less(t, time.Since(start), time.Second)
}

func TestSameValue(t *testing.T) {
	same := func(a, b string) bool { return sameValue(readLiteral(a), readLiteral(b)) }
	for _, p := range [][2]string{{"1", "1.0"}, {`"a"`, "a"}, {"null", "null"}, {"true", "true"}, {"[1,2]", "[1.0,2]"},
		{`{"a":1,"b":[null]}`, `{"b":[null],"a":1}`}} {
		require.True(t, same(p[0], p[1]), p)
	}
	for _, p := range [][2]string{{"1", `"1"`}, {"1", "2"}, {"null", "0"}, {"null", `""`}, {"true", `"true"`}, {"[1,2]", "[2,1]"}, {"[1]", "[1,1]"},
		{"[1]", "1"}, {`{"a":1}`, `{"a":2}`}, {`{"a":1}`, `{"b":1}`}, {`{"a":1}`, `{"a":1,"b":1}`}, {`{"a":1}`, "[1]"}} {
		require.False(t, same(p[0], p[1]), p)
		require.False(t, same(p[1], p[0]), p)
	}
}

func TestPlainText(t *testing.T) {
	for in, want := range map[string]string{`"a<b"`: "a<b", "1.50": "1.50", "null": "null", "true": "true",
		`{"b":"<", "a": [1]}`: `{"a":[1],"b":"<"}`} {
		require.Equal(t, want, plainText(readLiteral(in)))
	}
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string]int64{"0": 0, "2048": 2048, "10 B": 10, "2KiB": 2048, "1.5MiB": 1572864, " 1 KiB ": 1024} {
		got, err := ParseSize(in)
		require.NoError(t, err, in)
		require.Equal(t, want, got, in)
	}
	for _, in := range []string{"", "-1", "2XB", "KiB", "1e3", "1.", "99999999999999999999"} {
		_, err := ParseSize(in)
		require.EqualError(t, err, "write a size as 2048, 2KiB or 1.5MiB", in)
	}
}
