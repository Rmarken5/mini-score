package rest

import (
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
)

func buildBenchmarkScores() Scores {
	const numGames = 16
	teams := []string{"KC", "DET", "BUF", "MIA", "DAL", "PHI", "SF", "LAR", "GB", "CHI", "NYJ", "NE", "BAL", "CIN", "HOU", "IND"}
	base := time.Date(2024, time.September, 8, 13, 0, 0, 0, time.UTC)

	games := make([]repository.Game, 0, numGames)
	gts := make([]repository.GameTeamQuarterScore, 0, numGames*8)
	for i := 0; i < numGames; i++ {
		gameID := fmt.Sprintf("401%06d", 600000+i)
		gameTime := base.Add(time.Duration(i/4) * 4 * time.Hour)
		away := teams[(i*2)%len(teams)]
		home := teams[(i*2+1)%len(teams)]

		games = append(games, repository.Game{
			ID:        gameID,
			GameTime:  gameTime,
			Quarter:   "F",
			GameClock: "Final",
			AwayTeam:  away,
			HomeTeam:  home,
		})

		for q := 1; q <= 4; q++ {
			gts = append(gts,
				repository.GameTeamQuarterScore{
					GameID:           gameID,
					TeamAbbreviation: away,
					Quarter:          fmt.Sprintf("%d", q),
					Score:            fmt.Sprintf("%d", (i+q)%8),
				},
				repository.GameTeamQuarterScore{
					GameID:           gameID,
					TeamAbbreviation: home,
					Quarter:          fmt.Sprintf("%d", q),
					Score:            fmt.Sprintf("%d", (i+q+2)%8),
				},
			)
		}
	}

	return buildScoreFromDB(gts, games)
}

func BenchmarkScoresPrintScoreboard(b *testing.B) {
	date := time.Date(2024, time.September, 8, 0, 0, 0, 0, time.UTC)
	scores := buildBenchmarkScores()

	b.Run("desktop_3_per_line", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if err := scores.PrintScoreboard(io.Discard, date, 3); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("mobile_1_per_line", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if err := scores.PrintScoreboard(io.Discard, date, 1); err != nil {
				b.Fatal(err)
			}
		}
	})
}
