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

// TestDurationText: a duration is said in the unit that fits it:
// milliseconds below a second, seconds with one decimal below a minute, and
// minutes and seconds from there.
func TestDurationText(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0:                         "0ms",
		48 * time.Millisecond:     "48ms",
		48600 * time.Microsecond:  "49ms",
		999 * time.Millisecond:    "999ms",
		999600 * time.Microsecond: "1.0s",
		1000 * time.Millisecond:   "1.0s",
		2 * time.Second:           "2.0s",
		5016 * time.Millisecond:   "5.0s",
		12349 * time.Millisecond:  "12.3s",
		59940 * time.Millisecond:  "59.9s",
		59950 * time.Millisecond:  "1m 00s",
		60 * time.Second:          "1m 00s",
		65 * time.Second:          "1m 05s",
		65600 * time.Millisecond:  "1m 06s",
		time.Hour:                 "60m 00s",
	} {
		assert.Equal(t, want, core.FormatDuration(d), d)
	}
}
