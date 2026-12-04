package core

import (
	"fmt"
	"time"
)

// FormatSize renders a byte count: bytes below 1024, then KiB and MiB, the
// units of 1024 it is measured in, with one decimal.
func FormatSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
}

// FormatDuration renders a duration in the unit that fits it: whole
// milliseconds below a second, as 48ms; seconds with one decimal below a
// minute, as 5.0s; and minutes and seconds from there, as 1m 05s. Each is
// rounded to what it shows, so that 59.95s is 1m 00s.
func FormatDuration(d time.Duration) string {
	if ms := d.Round(time.Millisecond).Milliseconds(); ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	if tenths := d.Round(100*time.Millisecond).Milliseconds() / 100; tenths < 600 {
		return fmt.Sprintf("%d.%ds", tenths/10, tenths%10)
	}
	s := int64(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%dm %02ds", s/60, s%60)
}
