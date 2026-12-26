package core_test

import (
	"encoding/binary"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestBuiltins(t *testing.T) {
	now := time.Date(2026, 12, 27, 15, 30, 0, 7_900_000, time.FixedZone("IST", 5*3600+1800))
	got := core.Builtins(now, [24]byte{})
	require.Equal(t, map[string]string{
		"$uuid":         "00000000-0000-4000-8000-000000000000",
		"$timestamp":    "1798365600",
		"$isoTimestamp": "2026-12-27T10:00:00.007Z",
		"$randomInt":    "0",
	}, got)

	var random [24]byte
	for i := range random {
		random[i] = 0xff
	}
	require.Equal(t, "ffffffff-ffff-4fff-bfff-ffffffffffff", core.Builtins(now, random)["$uuid"], "version 4 and its variant")
	require.Regexp(t, regexp.MustCompile(`^[0-9a-f-]{36}$`), core.Builtins(now, random)["$uuid"])
}

func TestBuiltinRandomInt(t *testing.T) {
	seen := map[int]bool{}
	for i := range uint64(3000) {
		var random [24]byte
		binary.BigEndian.PutUint64(random[16:], i)
		n, err := strconv.Atoi(core.Builtins(time.Time{}, random)["$randomInt"])
		require.NoError(t, err)
		seen[n] = true
	}
	require.Len(t, seen, 1001)
	require.True(t, seen[0] && seen[1000], "both ends")
}

func TestExpandBuiltins(t *testing.T) {
	plain := core.NewScope(map[string]string{"$randomInt": "7"}, nil, []core.Variable{{Name: "a", Value: "{{$uuid}}"}})
	s := plain.WithBuiltins(map[string]string{"$uuid": "id", "$timestamp": "1", "$isoTimestamp": "iso", "$randomInt": "2"})
	for in, want := range map[string]string{
		"{{$uuid}} {{ $uuid }}":                    "id id",
		"{{$timestamp}}{{$isoTimestamp}}":          "1iso",
		"{{$randomInt}}":                           "7", // an override wins
		"{{a}}":                                    "{{$uuid}}",
		"{{$other}} {{$uuidx}} {{$}} {{$UUID}}":    "{{$other}} {{$uuidx}} {{$}} {{$UUID}}",
		"{{$$uuid}} {{uuid$}} {{$uuid.a}} {{$uuid": "{{$$uuid}} {{uuid$}} {{$uuid.a}} {{$uuid",
	} {
		out, missing, secrets := s.Expand(in)
		require.Equal(t, want, out, in)
		require.Empty(t, missing, in)
		require.Empty(t, secrets, in)
	}
	_, missing, _ := plain.Expand("{{$uuid}}")
	require.Equal(t, []string{"$uuid"}, missing, "the scope given is not changed")
}
