package core

import (
	"fmt"
	"time"
)

// FormatSize renders a byte count: bytes below 1024, then kB and MB (base
// 1024) with one decimal.
func FormatSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f kB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

// FormatDuration renders a duration in whole milliseconds, as 48ms.
func FormatDuration(d time.Duration) string {
	return fmt.Sprintf("%dms", d.Round(time.Millisecond).Milliseconds())
}
