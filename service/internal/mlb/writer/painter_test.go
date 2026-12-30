package writer

import (
	"strings"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildScore(homeAbbr, awayAbbr string, awayRuns, homeRuns []int, status string) *fetcher.FetchScoreResponse {
	innings := make(fetcher.Innings, len(awayRuns))
	for i := range awayRuns {
		innings[i] = fetcher.Inning{
			Num:        i + 1,
			OrdinalNum: "",
			Home:       fetcher.Home{Runs: homeRuns[i]},
			Away:       fetcher.Away{Runs: awayRuns[i]},
		}
	}
	var awayTotal, homeTotal int
	for i := range awayRuns {
		awayTotal += awayRuns[i]
		homeTotal += homeRuns[i]
	}
	return &fetcher.FetchScoreResponse{
		LiveData: fetcher.LiveData{
			Linescore: fetcher.Linescore{
				CurrentInning:        len(awayRuns),
				CurrentInningOrdinal: "9th",
				InningHalf:           "Top",
				Teams: fetcher.TeamStats{
					Home: fetcher.TeamStat{Runs: homeTotal, Hits: 7, Errors: 1},
					Away: fetcher.TeamStat{Runs: awayTotal, Hits: 5, Errors: 0},
				},
				Innings: innings,
			},
		},
		GameData: fetcher.GameData{
			Status: fetcher.GameStatus{StatusCode: status, DetailedState: "Final"},
			Teams: fetcher.Teams{
				Home: fetcher.TeamData{Abbreviation: homeAbbr, TeamName: homeAbbr},
				Away: fetcher.TeamData{Abbreviation: awayAbbr, TeamName: awayAbbr},
			},
			DateTime: fetcher.DateTime{Time: "1:05", AMPM: "PM"},
		},
	}
}

func contentLines(out string) []string {
	trimmed := strings.TrimRight(out, "\n")
	return strings.Split(trimmed, "\n")
}

func TestPainter_Write_SingleGameExactLayout(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	score := buildScore("WSH", "AZ", []int{1, 0, 0, 1, 0, 0, 3, 0, 0}, []int{0, 0, 1, 0, 0, 0, 0, 0, 2}, "F")

	painter := NewPainter(1, date)
	out, err := painter.Write([]*fetcher.FetchScoreResponse{score})
	require.NoError(t, err)

	lines := contentLines(out)
	require.Len(t, lines, 8)
	assert.Equal(t, "Jul, 04 2024", lines[0])
	assert.Equal(t, "", lines[1])
	assert.Equal(t, " * * * * * * * * * * * * * * * * * * * * * * * * * ", lines[2])
	assert.Equal(t, " *         1  2  3  4  5  6  7  8  9    R  H  E  * ", lines[3])
	assert.Equal(t, " * AZ      1  0  0  1  0  0  3  0  0    5  5  0  * ", lines[4])
	assert.Equal(t, " * Final                                         * ", lines[5])
	assert.Equal(t, " * WSH     0  0  1  0  0  0  0  0  2    3  7  1  * ", lines[6])
	assert.Equal(t, " * * * * * * * * * * * * * * * * * * * * * * * * * ", lines[7])

	for _, line := range lines[2:] {
		assert.Len(t, line, 51)
	}
}

func TestPainter_Write_ThreeGamesPerLine(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	makeScore := func(home, away string, runs int) *fetcher.FetchScoreResponse {
		return buildScore(home, away, []int{runs, 0, 0, 0, 0, 0, 0, 0, 0}, []int{0, 0, 0, 0, 0, 0, 0, 0, 0}, "F")
	}
	games := []*fetcher.FetchScoreResponse{
		makeScore("HOM", "AWY", 1),
		makeScore("HOM", "AWY", 2),
		makeScore("HOM", "AWY", 3),
		makeScore("HOM", "AWY", 4),
	}

	painter := NewPainter(3, date)
	out, err := painter.Write(games)
	require.NoError(t, err)

	lines := contentLines(out)
	// Header (date + blank) plus two 6-line rows.
	require.Len(t, lines, 2+12)

	firstRow := lines[2:8]
	secondRow := lines[8:14]
	for _, line := range firstRow {
		assert.Len(t, line, 51*3, "first row line should contain three games: %q", line)
	}
	for _, line := range secondRow {
		assert.Len(t, line, 51, "second row line should contain one game: %q", line)
	}
	// Border rows repeat the box border once per game.
	assert.Equal(t, strings.Repeat(lines[2][:51], 3), lines[2])
	assert.Equal(t, lines[2][:51], lines[8])
	// Every game appears in the row where it was laid out.
	assert.Contains(t, firstRow[2], " 1  5  0")
	assert.Contains(t, firstRow[2], " 2  5  0")
	assert.Contains(t, firstRow[2], " 3  5  0")
	assert.Contains(t, secondRow[2], " 4  5  0")
}

func TestPainter_Write_ExtraInnings(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	away := []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 1}
	home := []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 0}
	score := buildScore("HOM", "AWY", away, home, "F")

	painter := NewPainter(1, date)
	out, err := painter.Write([]*fetcher.FetchScoreResponse{score})
	require.NoError(t, err)

	lines := contentLines(out)
	require.Len(t, lines, 8)
	for _, line := range lines[2:] {
		assert.Len(t, line, 59, "extra inning should widen every line consistently: %q", line)
	}
	assert.Contains(t, lines[3], "10  11  ")
	assert.Equal(t, " * AWY     0  0  0  0  0  0  0  0  0   2   1    3  5  0  * ", lines[4])
}

func TestPainter_Write_FewerThanNineInningsPadded(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	score := buildScore("HOM", "AWY", []int{1, 2}, []int{0, 3}, "I")

	painter := NewPainter(1, date)
	out, err := painter.Write([]*fetcher.FetchScoreResponse{score})
	require.NoError(t, err)

	lines := contentLines(out)
	require.Len(t, lines, 8)
	for _, line := range lines[2:] {
		assert.Len(t, line, 51)
	}
	assert.Equal(t, " *         1  2  3  4  5  6  7  8  9    R  H  E  * ", lines[3])
	assert.Equal(t, " * AWY     1  2                         3  5  0  * ", lines[4])
	assert.Equal(t, " * Top 9th                                       * ", lines[5])
	assert.Equal(t, " * HOM     0  3                         3  7  1  * ", lines[6])
}

func TestPainter_Write_StatusFormatting(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	scores := []int{0}

	t.Run("pregame shows scheduled time", func(t *testing.T) {
		score := buildScore("HOM", "AWY", scores, scores, "S")
		out, err := NewPainter(1, date).Write([]*fetcher.FetchScoreResponse{score})
		require.NoError(t, err)
		assert.Contains(t, out, " * 1:05 PM")
	})

	t.Run("in progress shows inning", func(t *testing.T) {
		score := buildScore("HOM", "AWY", scores, scores, "I")
		out, err := NewPainter(1, date).Write([]*fetcher.FetchScoreResponse{score})
		require.NoError(t, err)
		assert.Contains(t, out, " * Top 9th")
	})

	t.Run("final shows detailed state", func(t *testing.T) {
		score := buildScore("HOM", "AWY", scores, scores, "F")
		out, err := NewPainter(1, date).Write([]*fetcher.FetchScoreResponse{score})
		require.NoError(t, err)
		assert.Contains(t, out, " * Final")
	})
}
