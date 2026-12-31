package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/nfl/logic/scheduler/controller"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseBackfillFlagsDefaultsToTodayEastern(t *testing.T) {
	loc := easternLocation()
	// 2026-12-31T02:00Z is still 2026-12-30 in America/New_York.
	now := time.Date(2026, time.December, 31, 2, 0, 0, 0, time.UTC)
	cfg, err := parseBackfillFlags([]string{"--from", "2026-01-12"}, now, loc)
	require.NoError(t, err)
	assert.Equal(t, "2026-01-12", cfg.from.Format(dateLayout))
	assert.Equal(t, "2026-12-30", cfg.to.Format(dateLayout))
	assert.Equal(t, 4, cfg.workers)
	assert.False(t, cfg.dryRun)
}

func TestParseBackfillFlagsExplicit(t *testing.T) {
	loc := easternLocation()
	cfg, err := parseBackfillFlags([]string{
		"--from", "2026-01-12",
		"--to", "2026-12-30",
		"--workers", "8",
		"--dry-run",
	}, time.Now(), loc)
	require.NoError(t, err)
	assert.Equal(t, "2026-01-12", cfg.from.Format(dateLayout))
	assert.Equal(t, "2026-12-30", cfg.to.Format(dateLayout))
	assert.Equal(t, 8, cfg.workers)
	assert.True(t, cfg.dryRun)
}

func TestParseBackfillFlagsValidation(t *testing.T) {
	loc := easternLocation()
	now := time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC)
	testCases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "missing from", args: nil, wantErr: "--from is required"},
		{name: "invalid from", args: []string{"--from", "2026/01/12"}, wantErr: "invalid --from"},
		{name: "invalid to", args: []string{"--from", "2026-01-12", "--to", "nope"}, wantErr: "invalid --to"},
		{name: "from after to", args: []string{"--from", "2026-12-31", "--to", "2026-12-30"}, wantErr: "after"},
		{name: "workers too low", args: []string{"--from", "2026-01-12", "--workers", "0"}, wantErr: "--workers"},
		{name: "workers too high", args: []string{"--from", "2026-01-12", "--workers", "9"}, wantErr: "--workers"},
		{name: "positional args", args: []string{"--from", "2026-01-12", "extra"}, wantErr: "unexpected positional"},
		{name: "unknown flag", args: []string{"--nope"}, wantErr: "flag provided but not defined"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseBackfillFlags(tc.args, now, loc)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func TestWriteBackfillSummary(t *testing.T) {
	var buf bytes.Buffer
	writeBackfillSummary(&buf, controller.BackfillSummary{
		DatesScanned:        353,
		EventsSeen:          100,
		FinalGames:          90,
		GamesInserted:       1,
		GamesUpdated:        2,
		GamesUnchanged:      87,
		NonFinalSkipped:     10,
		QuarterRowsPrepared: 720,
		Errors:              []string{"fetch scoreboard for 2026-01-13: boom"},
	}, true)
	out := buf.String()
	assert.Contains(t, out, "(dry run)")
	assert.Contains(t, out, "dates scanned:         353")
	assert.Contains(t, out, "games updated:         2")
	assert.Contains(t, out, "quarter rows prepared: 720")
	assert.Contains(t, out, "errors:                1")
	assert.Contains(t, out, "boom")
	assert.True(t, strings.Contains(out, "\n"))
}
