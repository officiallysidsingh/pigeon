package core_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestFormatSize(t *testing.T) {
	for n, want := range map[int64]string{
		0: "0 B", 212: "212 B", 1023: "1023 B", 1024: "1.0 KiB", 1434: "1.4 KiB",
		1<<20 - 1: "1024.0 KiB", 1 << 20: "1.0 MiB", 10 << 20: "10.0 MiB",
	} {
		assert.Equal(t, want, core.FormatSize(n), n)
	}
}

func TestFormatDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "0ms", 48 * time.Millisecond: "48ms", 48*time.Millisecond + 600*time.Microsecond: "49ms",
		2 * time.Second: "2000ms",
	} {
		assert.Equal(t, want, core.FormatDuration(d), d)
	}
}
