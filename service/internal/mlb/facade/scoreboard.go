package facade

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/scoreboard"
)

// Scoreboard returns the structured scoreboard for the Eastern calendar day of
// date, using the same database-first/fallback loading path as the text routes.
func (sf *ScoreFacadeImpl) Scoreboard(ctx context.Context, date time.Time) (scoreboard.Board, error) {
	scores, err := sf.loadScores(ctx, date)
	if err != nil {
		return scoreboard.Board{}, err
	}
	return scoreboard.NewBoard(date, scoreboard.LeagueMLB, scoreboardGamesFromFetch(scores)), nil
}

func scoreboardGamesFromFetch(scores []*fetcher.FetchScoreResponse) []scoreboard.Game {
	games := make([]scoreboard.Game, 0, len(scores))
	for _, score := range scores {
		if score == nil {
			continue
		}
		games = append(games, scoreboardGameFromFetch(score))
	}
	scoreboard.SortGames(games)
	return games
}

func scoreboardGameFromFetch(score *fetcher.FetchScoreResponse) scoreboard.Game {
	status := classifyMLBStatus(score)
	return scoreboard.Game{
		ID:        strconv.Itoa(score.GamePk),
		StartTime: score.GameData.DateTime.DateTime.UTC(),
		Away:      mlbScoreboardTeam(score.GameData.Teams.Away, score.LiveData.Linescore.Teams.Away.Runs),
		Home:      mlbScoreboardTeam(score.GameData.Teams.Home, score.LiveData.Linescore.Teams.Home.Runs),
		Status:    status,
		Detail:    mlbScoreboardDetail(score, status),
	}
}

func mlbScoreboardTeam(team fetcher.TeamData, runs int) scoreboard.Team {
	abbr := team.Abbreviation
	if abbr == "" {
		abbr = team.TeamName
	}
	return scoreboard.Team{Abbr: abbr, Score: runs}
}

func classifyMLBStatus(score *fetcher.FetchScoreResponse) scoreboard.Status {
	code := strings.ToUpper(strings.TrimSpace(score.GameData.Status.StatusCode))
	detailed := strings.ToLower(strings.TrimSpace(score.GameData.Status.DetailedState))

	switch code {
	case "I":
		return scoreboard.StatusLive
	case "F", "O":
		return scoreboard.StatusFinal
	case "D":
		return scoreboard.StatusDelayed
	case "T":
		return scoreboard.StatusPostponed
	case "C":
		if strings.Contains(detailed, "completed") {
			return scoreboard.StatusFinal
		}
		return scoreboard.StatusCanceled
	case "P", "S":
		return scoreboard.StatusPre
	}

	switch {
	case strings.Contains(detailed, "delay") || strings.Contains(detailed, "suspend"):
		return scoreboard.StatusDelayed
	case strings.Contains(detailed, "postpon"):
		return scoreboard.StatusPostponed
	case strings.Contains(detailed, "cancel"):
		return scoreboard.StatusCanceled
	case strings.Contains(detailed, "final") || strings.Contains(detailed, "game over") || strings.Contains(detailed, "completed"):
		return scoreboard.StatusFinal
	case strings.Contains(detailed, "in progress"):
		return scoreboard.StatusLive
	default:
		return scoreboard.StatusPre
	}
}

func mlbScoreboardDetail(score *fetcher.FetchScoreResponse, status scoreboard.Status) string {
	switch status {
	case scoreboard.StatusFinal:
		return "Final"
	case scoreboard.StatusDelayed:
		return "Delayed"
	case scoreboard.StatusPostponed:
		return "Postponed"
	case scoreboard.StatusCanceled:
		return "Canceled"
	case scoreboard.StatusLive:
		half := normalizeMLBInningHalf(score.LiveData.Linescore.InningHalf)
		ordinal := strings.TrimSpace(score.LiveData.Linescore.CurrentInningOrdinal)
		if ordinal == "" && score.LiveData.Linescore.CurrentInning > 0 {
			ordinal = strconv.Itoa(score.LiveData.Linescore.CurrentInning)
		}
		if half != "" && ordinal != "" {
			return half + " " + ordinal
		}
		return "Live"
	default:
		start := strings.TrimSpace(score.GameData.DateTime.Time)
		ampm := strings.TrimSpace(score.GameData.DateTime.AMPM)
		if start != "" && ampm != "" {
			return start + " " + ampm
		}
		if !score.GameData.DateTime.DateTime.IsZero() {
			return score.GameData.DateTime.DateTime.In(easternLocation).Format("3:04 PM")
		}
		if start != "" {
			return start
		}
		return "TBD"
	}
}

func normalizeMLBInningHalf(half string) string {
	switch strings.ToLower(strings.TrimSpace(half)) {
	case "top":
		return "Top"
	case "bottom", "bot":
		return "Bot"
	case "middle", "mid":
		return "Mid"
	case "end":
		return "End"
	default:
		return strings.TrimSpace(half)
	}
}
