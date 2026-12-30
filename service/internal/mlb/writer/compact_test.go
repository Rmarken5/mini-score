package writer

import (
	"strings"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func compactTestScore(home, away string, awayRuns, homeRuns int, statusCode string, gameTime time.Time) *fetcher.FetchScoreResponse {
	score := buildScore(home, away, []int{awayRuns}, []int{homeRuns}, statusCode)
	score.LiveData.Linescore.Teams.Away.Runs = awayRuns
	score.LiveData.Linescore.Teams.Home.Runs = homeRuns
	score.GameData.DateTime.DateTime = gameTime
	return score
}

func TestWriteCompact_FinalLiveScheduled(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)

	final := compactTestScore("PHI", "MIA", 0, 7, "F", time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC))
	final.GameData.Status.DetailedState = "Final"

	liveTop := compactTestScore("HOM", "AWY", 2, 3, "I", time.Date(2024, time.July, 4, 17, 10, 0, 0, time.UTC))
	liveTop.LiveData.Linescore.InningHalf = "Top"
	liveTop.LiveData.Linescore.CurrentInningOrdinal = "7th"

	liveBottom := compactTestScore("HOM", "AWY", 2, 3, "I", time.Date(2024, time.July, 4, 18, 0, 0, 0, time.UTC))
	liveBottom.LiveData.Linescore.InningHalf = "Bottom"
	liveBottom.LiveData.Linescore.CurrentInningOrdinal = "7th"

	liveMiddle := compactTestScore("HOM", "AWY", 2, 3, "I", time.Date(2024, time.July, 4, 19, 0, 0, 0, time.UTC))
	liveMiddle.LiveData.Linescore.InningHalf = "Middle"
	liveMiddle.LiveData.Linescore.CurrentInningOrdinal = "7th"

	scheduled := compactTestScore("NYY", "BOS", 0, 0, "S", time.Date(2024, time.July, 4, 23, 5, 0, 0, time.UTC))
	scheduled.LiveData.Linescore.InningHalf = ""
	scheduled.LiveData.Linescore.CurrentInningOrdinal = ""
	scheduled.GameData.DateTime.Time = ""
	scheduled.GameData.DateTime.AMPM = ""

	scheduledWithTime := compactTestScore("CHC", "STL", 0, 0, "P", time.Date(2024, time.July, 4, 23, 30, 0, 0, time.UTC))
	scheduledWithTime.LiveData.Linescore.InningHalf = ""
	scheduledWithTime.LiveData.Linescore.CurrentInningOrdinal = ""
	scheduledWithTime.GameData.DateTime.Time = "7:30"
	scheduledWithTime.GameData.DateTime.AMPM = "PM"

	out, err := WriteCompact([]*fetcher.FetchScoreResponse{
		scheduledWithTime,
		liveBottom,
		final,
		liveMiddle,
		scheduled,
		liveTop,
	}, date)
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(out, "\n"))

	lines := contentLines(out)
	assert.Equal(t, []string{
		"Jul, 04 2024",
		"MIA@PHI 0-7 Final",
		"AWY@HOM 2-3 Top 7th",
		"AWY@HOM 2-3 Bot 7th",
		"AWY@HOM 2-3 Mid 7th",
		"BOS@NYY 0-0 7:05 PM",
		"STL@CHC 0-0 7:30 PM",
	}, lines)

	for _, line := range lines[1:] {
		assert.NotContains(t, line, "*")
		assert.False(t, strings.Contains(line, "─"))
	}
}

func TestWriteCompact_NoGames(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	out, err := WriteCompact(nil, date)
	require.NoError(t, err)
	assert.Equal(t, "Jul, 04 2024\n", out)
}
