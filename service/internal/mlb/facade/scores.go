package facade

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/mlb/repository"
	"github.com/rmarken5/mini-score/service/internal/mlb/writer"
	"github.com/rmarken5/mini-score/service/internal/rest/user-agent"
	"github.com/rs/zerolog"
)

var easternLocation = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("EST", -5*60*60)
	}
	return loc
}()

type (
	ScoreFacade interface {
		ProcessScores(ctx context.Context, date time.Time) (string, error)
	}

	// CompactScoreFacade is implemented by ScoreFacadeImpl and exposes the
	// compact single-line-per-game renderer alongside the pretty output.
	CompactScoreFacade interface {
		ScoreFacade
		ProcessScoresCompact(ctx context.Context, date time.Time) (string, error)
	}

	// GameReader is the database read surface needed to render an MLB
	// scoreboard. It is satisfied by *repository.Repository.
	GameReader interface {
		ListGames(ctx context.Context, start, end time.Time) ([]repository.Game, error)
		ListInnings(ctx context.Context, start, end time.Time) ([]repository.InningScore, error)
	}

	ScoreFacadeImpl struct {
		logger zerolog.Logger
		reader GameReader
	}
)

// NewScoreFacade builds the database-backed MLB scoreboard facade. The HTTP
// service reads only stored games/innings and never calls the MLB API.
func NewScoreFacade(logger zerolog.Logger, db *sqlx.DB) *ScoreFacadeImpl {
	return &ScoreFacadeImpl{
		logger: logger.With().Str("service", "mlbFacade").Logger(),
		reader: repository.New(db),
	}
}

func newScoreFacadeWithReader(logger zerolog.Logger, reader GameReader) *ScoreFacadeImpl {
	return &ScoreFacadeImpl{
		logger: logger.With().Str("service", "mlbFacade").Logger(),
		reader: reader,
	}
}

func ProcessScores(facade ScoreFacade, ctx context.Context, date time.Time) (string, error) {
	return facade.ProcessScores(ctx, date)
}

func (sf *ScoreFacadeImpl) ProcessScores(ctx context.Context, date time.Time) (string, error) {
	scores, err := sf.scoresForDate(ctx, date)
	if err != nil {
		return "", err
	}

	gamesPerLine := 1
	if !user_agent.IsMobile(ctx) {
		gamesPerLine = 3
	}

	sorted := make([]*fetcher.FetchScoreResponse, len(scores))
	copy(sorted, scores)
	sort.Sort(fetcher.ByGameTime(sorted))

	return writer.NewPainter(gamesPerLine, date).Write(sorted)
}

func (sf *ScoreFacadeImpl) ProcessScoresCompact(ctx context.Context, date time.Time) (string, error) {
	scores, err := sf.scoresForDate(ctx, date)
	if err != nil {
		return "", err
	}
	return writer.WriteCompact(scores, date)
}

// scoresForDate loads the games whose start time falls on the Eastern calendar
// day of date. Dates outside the worker's synced window simply yield no games.
func (sf *ScoreFacadeImpl) scoresForDate(ctx context.Context, date time.Time) ([]*fetcher.FetchScoreResponse, error) {
	start, end := mlbDayWindow(date)
	games, err := sf.reader.ListGames(ctx, start, end)
	if err != nil {
		sf.logger.Error().Err(err).Time("start", start).Time("end", end).Msg("while listing MLB games")
		return nil, fmt.Errorf("listing MLB games: %w", err)
	}
	if len(games) == 0 {
		return nil, nil
	}

	innings, err := sf.reader.ListInnings(ctx, start, end)
	if err != nil {
		sf.logger.Error().Err(err).Time("start", start).Time("end", end).Msg("while listing MLB innings")
		return nil, fmt.Errorf("listing MLB innings: %w", err)
	}

	byGame := make(map[string][]repository.InningScore, len(games))
	for _, inning := range innings {
		byGame[inning.GameID] = append(byGame[inning.GameID], inning)
	}

	scores := make([]*fetcher.FetchScoreResponse, 0, len(games))
	for _, game := range games {
		scores = append(scores, scoreFromGame(game, byGame[game.ID]))
	}
	return scores, nil
}

func mlbDayWindow(date time.Time) (time.Time, time.Time) {
	year, month, day := date.Date()
	start := time.Date(year, month, day, 0, 0, 0, 0, easternLocation)
	return start, start.AddDate(0, 0, 1)
}

func scoreFromGame(game repository.Game, innings []repository.InningScore) *fetcher.FetchScoreResponse {
	byNumber := make(map[int]*fetcher.Inning, len(innings))
	for _, inning := range innings {
		existing, ok := byNumber[inning.Inning]
		if !ok {
			existing = &fetcher.Inning{Num: inning.Inning}
			byNumber[inning.Inning] = existing
		}
		switch inning.Half {
		case "away":
			existing.Away.Runs = inning.Runs
		case "home":
			existing.Home.Runs = inning.Runs
		}
	}
	numbers := make([]int, 0, len(byNumber))
	for number := range byNumber {
		numbers = append(numbers, number)
	}
	sort.Ints(numbers)
	inningList := make(fetcher.Innings, 0, len(numbers))
	for _, number := range numbers {
		inningList = append(inningList, *byNumber[number])
	}

	localStart := game.GameTime.In(easternLocation)
	gamePk, _ := strconv.Atoi(game.ID)

	return &fetcher.FetchScoreResponse{
		GamePk: gamePk,
		LiveData: fetcher.LiveData{
			Linescore: fetcher.Linescore{
				CurrentInning:        game.CurrentInning,
				CurrentInningOrdinal: game.CurrentInningOrdinal,
				InningHalf:           game.InningHalf,
				Teams: fetcher.TeamStats{
					Away: fetcher.TeamStat{Runs: game.AwayScore, Hits: game.AwayHits, Errors: game.AwayErrors},
					Home: fetcher.TeamStat{Runs: game.HomeScore, Hits: game.HomeHits, Errors: game.HomeErrors},
				},
				Innings: inningList,
			},
		},
		GameData: fetcher.GameData{
			Status: fetcher.GameStatus{
				StatusCode:     game.StatusCode,
				CodedGameState: game.StatusCode,
				DetailedState:  game.DetailedState,
			},
			Teams: fetcher.Teams{
				Away: fetcher.TeamData{Abbreviation: game.AwayTeam, TeamName: game.AwayTeam, Name: game.AwayTeam},
				Home: fetcher.TeamData{Abbreviation: game.HomeTeam, TeamName: game.HomeTeam, Name: game.HomeTeam},
			},
			DateTime: fetcher.DateTime{
				DateTime: game.GameTime,
				Time:     localStart.Format("3:04"),
				AMPM:     localStart.Format("PM"),
			},
		},
	}
}
