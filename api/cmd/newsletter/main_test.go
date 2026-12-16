package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseArgs(t *testing.T) {
	opts, err := parseArgs([]string{"send-weekly", "-week", "2026-12-16", "-to", "ash@example.com", "-pace", "2s"})
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC), opts.week)
	require.Equal(t, "ash@example.com", opts.to)
	require.Equal(t, 2*time.Second, opts.pace)

	opts, err = parseArgs([]string{"send-weekly"})
	require.NoError(t, err)
	require.WithinDuration(t, time.Now(), opts.week, time.Minute)
	require.Equal(t, time.Second, opts.pace)

	for _, bad := range [][]string{
		nil,
		{"send"},
		{"send-weekly", "-week", "12/14/2026"},
		{"send-weekly", "-dry-run", "-to", "ash@example.com"},
		{"send-weekly", "extra"},
	} {
		_, err := parseArgs(bad)
		require.Error(t, err, bad)
	}
}
