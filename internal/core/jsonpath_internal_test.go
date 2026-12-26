package core

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const pathDoc = `{"id":1234567890123456789,"n":null,"items":[{"id":1,"p":2.50},{"id":2,"p":9}],"o":{"e":5,"a":1,"d":4,"b":2,"c":3},
	"big":[{"id":9007199254740993},{"id":9007199254740992}]}`

func findIn(t *testing.T, path string) (string, bool) {
	t.Helper()
	p, err := parsePath(path)
	require.NoError(t, err, path)
	v, ok := p.find(readLiteral(pathDoc))
	return compactJSON(v), ok
}

func TestFind(t *testing.T) {
	for path, want := range map[string]string{
		"$.id": "1234567890123456789", "$.n": "null", "$.items[-1].p": "9", "$.items[*].id": "[1,2]", "$.items[0:1].p": "[2.50]",
		"$.items[?@.p<5].id": "[1]", "$.items..id": "[1,2]", "$['id']": "1234567890123456789",
	} {
		got, ok := findIn(t, path)
		require.True(t, ok, path)
		require.Equal(t, want, got, path)
	}
	for _, path := range []string{"$.none", "$.items[9].id", "$.items[*].none", "$.items[?@.p>99]"} {
		_, ok := findIn(t, path)
		require.False(t, ok, path)
	}
}

func TestFindHasOneOrder(t *testing.T) {
	for range 50 {
		got, _ := findIn(t, "$.o.*")
		require.Equal(t, "[1,2,3,4,5]", got)
	}
}

// TestFilterNumbersAreFloats records a limit of the library, which the
// guide tells: numbers compared inside a filter lose their last digits. A
// version that no longer does fails here, and the guide can then say so.
func TestFilterNumbersAreFloats(t *testing.T) {
	got, _ := findIn(t, "$.big[?@.id==9007199254740993].id")
	require.Equal(t, "[9007199254740993,9007199254740992]", got)
}

func TestParsePathErrors(t *testing.T) {
	for path, want := range map[string]string{"": "unexpected end of input", "id": "unexpected identifier at position 1",
		"$.items[": "unexpected eof at position 9", "\u0020$.id": "unexpected blank space at position 1"} {
		_, err := parsePath(path)
		require.EqualError(t, err, want, path)
	}
}
