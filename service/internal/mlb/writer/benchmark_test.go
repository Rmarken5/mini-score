package writer

import (
	"fmt"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
)

func buildBenchmarkMLBScores() []*fetcher.FetchScoreResponse {
	const numGames = 10
	teams := []string{"BAL", "CIN", "NYY", "BOS", "TOR", "TB", "CLE", "MIN", "DET", "CWS", "HOU", "TEX", "SEA", "OAK", "LAA", "LAD", "SF", "SD", "NYM", "ATL"}

	scores := make([]*fetcher.FetchScoreResponse, 0, numGames)
	for i := 0; i < numGames; i++ {
		away := teams[(i*2)%len(teams)]
		home := teams[(i*2+1)%len(teams)]
		status := "I"
		if i%2 == 0 {
			status = "F"
		}

		innings := make(fetcher.Innings, 9)
		var awayRuns, homeRuns int
		for inning := range innings {
			a := (i + inning) % 4
			h := (i + inning + 1) % 3
			innings[inning] = fetcher.Inning{
				Num:        inning + 1,
				OrdinalNum: fmt.Sprintf("%d", inning+1),
				Away:       fetcher.Away{Runs: a},
				Home:       fetcher.Home{Runs: h},
			}
			awayRuns += a
			homeRuns += h
		}

		scores = append(scores, &fetcher.FetchScoreResponse{
			LiveData: fetcher.LiveData{
				Linescore: fetcher.Linescore{
					CurrentInning:        9,
					CurrentInningOrdinal: "9th",
					InningHalf:           "Top",
					Teams: fetcher.TeamStats{
						Away: fetcher.TeamStat{Runs: awayRuns, Hits: 8, Errors: 0},
						Home: fetcher.TeamStat{Runs: homeRuns, Hits: 6, Errors: 1},
					},
					Innings: innings,
				},
			},
			GameData: fetcher.GameData{
				Status: fetcher.GameStatus{
					StatusCode:    status,
					DetailedState: "Final",
				},
				Teams: fetcher.Teams{
					Away: fetcher.TeamData{Abbreviation: away, TeamName: away},
					Home: fetcher.TeamData{Abbreviation: home, TeamName: home},
				},
				DateTime: fetcher.DateTime{
					DateTime: time.Date(2024, time.July, 4, 13+i%6, 5, 0, 0, time.UTC),
					Time:     "1:05",
					AMPM:     "PM",
				},
			},
		})
	}
	return scores
}

func BenchmarkPainterWrite(b *testing.B) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	scores := buildBenchmarkMLBScores()

	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := NewPainter(3, date).Write(scores); err != nil {
			b.Fatal(err)
		}
	}
}
