package tui

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestComputeLayout(t *testing.T) {
	tests := []struct {
		name     string
		w, h     int
		expanded bool
		want     Layout
	}{
		{name: "too narrow", w: 79, h: 24, want: Layout{TooSmall: true}},
		{name: "too short", w: 80, h: 23, want: Layout{TooSmall: true}},
		{name: "zero", w: 0, h: 0, want: Layout{TooSmall: true}},
		{name: "minimum", w: 80, h: 24, want: Layout{
			Header:   Rect{X: 0, Y: 0, W: 80, H: 1},
			Sidebar:  Rect{X: 0, Y: 1, W: 24, H: 22},
			Request:  Rect{X: 24, Y: 1, W: 56, H: 11},
			Response: Rect{X: 24, Y: 12, W: 56, H: 11},
			Footer:   Rect{X: 0, Y: 23, W: 80, H: 1},
		}},
		{name: "medium", w: 100, h: 30, want: Layout{
			Roomy:    true,
			Header:   Rect{X: 0, Y: 0, W: 100, H: 1},
			Sidebar:  Rect{X: 0, Y: 1, W: 25, H: 28},
			Request:  Rect{X: 25, Y: 1, W: 75, H: 14},
			Response: Rect{X: 25, Y: 15, W: 75, H: 14},
			Footer:   Rect{X: 0, Y: 29, W: 100, H: 1},
		}},
		{name: "odd body height", w: 120, h: 25, want: Layout{
			Header:   Rect{X: 0, Y: 0, W: 120, H: 1},
			Sidebar:  Rect{X: 0, Y: 1, W: 30, H: 23},
			Request:  Rect{X: 30, Y: 1, W: 90, H: 11},
			Response: Rect{X: 30, Y: 12, W: 90, H: 12},
			Footer:   Rect{X: 0, Y: 24, W: 120, H: 1},
		}},
		{name: "wide", w: 200, h: 60, want: Layout{
			Roomy:    true,
			Header:   Rect{X: 0, Y: 0, W: 200, H: 1},
			Sidebar:  Rect{X: 0, Y: 1, W: 40, H: 58},
			Request:  Rect{X: 40, Y: 1, W: 160, H: 29},
			Response: Rect{X: 40, Y: 30, W: 160, H: 29},
			Footer:   Rect{X: 0, Y: 59, W: 200, H: 1},
		}},
		{name: "expanded", w: 100, h: 30, expanded: true, want: Layout{
			Roomy:    true,
			Header:   Rect{X: 0, Y: 0, W: 100, H: 1},
			Response: Rect{X: 0, Y: 1, W: 100, H: 28},
			Footer:   Rect{X: 0, Y: 29, W: 100, H: 1},
		}},
		{name: "expanded too small", w: 50, h: 30, expanded: true, want: Layout{TooSmall: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, ComputeLayout(tt.w, tt.h, tt.expanded))
		})
	}
}

func TestLayoutIsRoomyFromThirtyRows(t *testing.T) {
	require.False(t, ComputeLayout(80, 29, false).Roomy)
	require.True(t, ComputeLayout(80, 30, false).Roomy)
	require.True(t, ComputeLayout(80, 30, true).Roomy)
	require.False(t, ComputeLayout(79, 30, false).Roomy)
}
