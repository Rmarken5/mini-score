// Package mapping converts upstream MLB scoreboard responses into database
// rows. It is shared by the background worker and the HTTP read fallback.
package mapping

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/mlb/repository"
)

// MapGame converts a hydrated MLB scoreboard response into a game row and its
// inning score rows. It returns false when required fields are missing.
func MapGame(response fetcher.FetchScoreResponse) (repository.Game, []repository.InningScore, bool) {
	if response.GamePk <= 0 {
		return repository.Game{}, nil, false
	}
	away := strings.TrimSpace(response.GameData.Teams.Away.Abbreviation)
	home := strings.TrimSpace(response.GameData.Teams.Home.Abbreviation)
	if away == "" || home == "" {
		return repository.Game{}, nil, false
	}
	if response.GameData.DateTime.DateTime.IsZero() {
		return repository.Game{}, nil, false
	}

	id := strconv.Itoa(response.GamePk)
	game := repository.Game{
		ID:                   id,
		GameTime:             response.GameData.DateTime.DateTime.UTC(),
		StatusCode:           response.GameData.Status.StatusCode,
		DetailedState:        response.GameData.Status.DetailedState,
		AwayTeam:             away,
		HomeTeam:             home,
		AwayScore:            response.LiveData.Linescore.Teams.Away.Runs,
		HomeScore:            response.LiveData.Linescore.Teams.Home.Runs,
		AwayHits:             response.LiveData.Linescore.Teams.Away.Hits,
		HomeHits:             response.LiveData.Linescore.Teams.Home.Hits,
		AwayErrors:           response.LiveData.Linescore.Teams.Away.Errors,
		HomeErrors:           response.LiveData.Linescore.Teams.Home.Errors,
		CurrentInning:        response.LiveData.Linescore.CurrentInning,
		CurrentInningOrdinal: response.LiveData.Linescore.CurrentInningOrdinal,
		InningHalf:           response.LiveData.Linescore.InningHalf,
	}

	innings := make([]repository.InningScore, 0, len(response.LiveData.Linescore.Innings)*2)
	for index, inning := range response.LiveData.Linescore.Innings {
		number := inning.Num
		if number <= 0 {
			number = index + 1
		}
		innings = append(innings,
			repository.InningScore{GameID: id, Half: "away", Inning: number, Runs: inning.Away.Runs},
			repository.InningScore{GameID: id, Half: "home", Inning: number, Runs: inning.Home.Runs},
		)
	}
	return game, innings, true
}

// Fingerprint returns a stable representation of a game and its innings for
// change detection.
func Fingerprint(game repository.Game, innings []repository.InningScore) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s|%d|%s|%s|%s|%s|%d|%d|%d|%d|%d|%d|%d|%s|%s",
		game.ID, game.GameTime.UTC().Unix(), game.StatusCode, game.DetailedState, game.AwayTeam, game.HomeTeam,
		game.AwayScore, game.HomeScore, game.AwayHits, game.HomeHits, game.AwayErrors, game.HomeErrors,
		game.CurrentInning, game.CurrentInningOrdinal, game.InningHalf,
	)
	for _, inning := range innings {
		fmt.Fprintf(&sb, "|%s:%d:%d", inning.Half, inning.Inning, inning.Runs)
	}
	return sb.String()
}
