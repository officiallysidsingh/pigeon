package buildinfo_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/buildinfo"
)

func TestInfoString(t *testing.T) {
	got := buildinfo.Info{Version: "v0.1.0", Commit: "abc1234", Date: "2026-11-29"}.String()
	require.Equal(t, "pigeon v0.1.0 (commit abc1234, built 2026-11-29)", got)
}

func TestInfoUserAgent(t *testing.T) {
	require.Equal(t, "pigeon/v0.1.0", buildinfo.Info{Version: "v0.1.0"}.UserAgent())
	require.Equal(t, "pigeon", buildinfo.Info{}.UserAgent())
}
