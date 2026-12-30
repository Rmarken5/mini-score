package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"github.com/jmoiron/sqlx"
	"github.com/rs/zerolog"
	"strings"
	"time"
)

type GameDAOImpl struct {
	logger zerolog.Logger
	db     *sqlx.DB
}

func NewGameDAOImpl(logger zerolog.Logger, db *sqlx.DB) *GameDAOImpl {

	return &GameDAOImpl{
		logger: logger.With().Str("repo", "GameDAO").Logger(),
		db:     db,
	}
}

const insertGameStmt = `insert into game (id, game_time, quarter, game_clock, away_team, home_team)
values (:id, :game_time, :quarter, :game_clock, :away_team, :home_team);`

func (g *GameDAOImpl) InsertGame(game Game) error {
	logger := g.logger.With().Str("method", "InsertGame").Logger()
	logger.Debug().Msgf("inserting game: %+v", game)

	_, err := g.db.NamedExec(insertGameStmt, &game)
	if err != nil {
		return errors.Join(err, ErrInsertGame)
	}

	return nil
}

func (g *GameDAOImpl) InsertGameWithQuarterScores(game Game, quarterScores []GameQuarterScore) error {
	logger := g.logger.With().Str("method", "InsertGameWithQuarterScores").Logger()
	logger.Debug().Msgf("inserting game with %d quarter scores: %+v", len(quarterScores), game)

	tx, err := g.db.Beginx()
	if err != nil {
		return errors.Join(err, ErrInsertGame)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if _, err := tx.NamedExec(insertGameStmt, &game); err != nil {
		return errors.Join(err, ErrInsertGame)
	}
	for i := range quarterScores {
		if _, err := tx.NamedExec(insertQuarterScoreStmt, &quarterScores[i]); err != nil {
			return errors.Join(err, ErrInsertQuarterScore)
		}
	}
	if err := tx.Commit(); err != nil {
		return errors.Join(err, ErrInsertGame)
	}
	return nil
}

const getGamesStmt = "select id, game_time, quarter, game_clock, away_team, home_team, created_at, updated_at, deleted_at from game where deleted_at is null and game_time >= $1"

func (g *GameDAOImpl) GetGames(start time.Time, end *time.Time) ([]Game, error) {
	logger := g.logger.With().Str("method", "GetGames").Logger()
	logger.Debug().Msgf("getting games between %s and %s", start, end)

	args := []interface{}{start}
	stmt := getGamesStmt
	if end != nil {
		stmt += " and game_time <= $2"
		args = append(args, end)
	}
	games := &[]Game{}
	err := g.db.Select(games, stmt, args...)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			logger.Debug().Msgf("No game for %s, %s, %s", start, end, err)
			return nil, errors.Join(err, ErrNoGames)
		}
		logger.Debug().Msgf("sql error: %s", err)
		return nil, errors.Join(err, ErrSqlError)
	}

	return *games, nil
}

const GetGamesWithTeamAbvStmt = `SELECT
    g.id,
    t_away.abbreviation AS away_team,
    t_home.abbreviation AS home_team,
    g.game_time, 
    g.game_clock,
    g.quarter
FROM
    game AS g
        INNER JOIN
    team AS t_away ON g.away_team = t_away.id
        INNER JOIN
    team AS t_home ON g.home_team = t_home.id where g.deleted_at is null and g.game_time >= $1`

func (g *GameDAOImpl) GetGamesWithTeamAbv(start time.Time, end *time.Time) ([]Game, error) {
	logger := g.logger.With().Str("method", "GetGamesWithTeamAbv").Logger()
	logger.Debug().Msgf("getting games between %s and %s", start, end)

	args := []interface{}{start}
	stmt := GetGamesWithTeamAbvStmt
	if end != nil {
		stmt += " and g.game_time <= $2"
		args = append(args, end)
	}
	games := &[]Game{}
	err := g.db.Select(games, stmt, args...)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			logger.Debug().Msgf("No game for %s, %s, %s", start, end, err)
			return nil, errors.Join(err, ErrNoGames)
		}
		logger.Debug().Msgf("sql error: %s", err)
		return nil, errors.Join(err, ErrSqlError)
	}

	return *games, nil
}

const getGameStmt = "select id, game_time, quarter, game_clock, away_team, home_team, created_at, updated_at, deleted_at from game where id=$1 and deleted_at is null;"

func (g *GameDAOImpl) GetGame(gameID string) (Game, error) {
	logger := g.logger.With().Str("method", "GetGame").Logger()
	logger.Debug().Msgf("getting game for gameID %s", gameID)

	var game = &Game{}
	err := g.db.Get(game, getGameStmt, gameID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			logger.Debug().Msgf("No game for %s, %s", gameID, err)
			return Game{}, errors.Join(err, ErrNoGame)
		}
		return Game{}, errors.Join(err, ErrSqlError)
	}

	return *game, nil
}

const updateQuarterGameClock = "UPDATE GAME set game_clock = $1, quarter = $2 where id = $3 and deleted_at is null"

func (g *GameDAOImpl) UpdateQuarterGameClock(gameID string, quarter string, gameClock string) error {
	logger := g.logger.With().Str("method", "UpdateQuarterGameClock").Logger()
	logger.Debug().Msgf("updating game %s", gameID)

	res, err := g.db.Exec(updateQuarterGameClock, gameClock, quarter, gameID)
	if err != nil {
		logger.Debug().Msgf("error updating game %s, %s", gameID, err)
		return errors.Join(err, ErrUpdateGameClock)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return errors.Join(err, ErrUpdateGameClock)
	}
	if rows == 0 {
		return fmt.Errorf("game %s not found: %w", gameID, errors.Join(ErrNoGame, ErrUpdateGameClock))
	}

	return nil
}

const updateGameClock = "UPDATE GAME set game_clock = $1 where id = $2 and deleted_at is null"

func (g *GameDAOImpl) UpdateGameClock(gameID string, gameClock string) error {
	logger := g.logger.With().Str("method", "UpdateGameClock").Logger()
	logger.Debug().Msgf("updating game %s", gameID)

	res, err := g.db.Exec(updateGameClock, gameClock, gameID)
	if err != nil {
		logger.Debug().Msgf("error updating game clock %s, %s", gameID, err)
		return errors.Join(err, ErrUpdateGameClock)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return errors.Join(err, ErrUpdateGameClock)
	}
	if rows == 0 {
		return fmt.Errorf("game %s not found: %w", gameID, errors.Join(ErrNoGame, ErrUpdateGameClock))
	}

	return nil
}

const updateGameTimeStmt = "UPDATE GAME SET game_time=$1 WHERE id=$2"

func (g *GameDAOImpl) UpdateGameTime(gameID string, gameTime time.Time) error {
	logger := g.logger.With().Str("method", "UpdateGameTime").Logger()
	logger.Debug().Msgf("updating game %s with gameTime: %v", gameID, gameTime)
	res, err := g.db.Exec(updateGameTimeStmt, gameTime, gameID)
	if err != nil {
		return errors.Join(err, ErrUpdateGameTime)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return errors.Join(err, ErrUpdateGameTime)
	}
	if rows == 0 {
		return fmt.Errorf("game %s not found: %w", gameID, errors.Join(ErrNoGame, ErrUpdateGameTime))
	}
	return nil
}

const updateGamesBatchSuffix = ") AS v(id, game_time, quarter, game_clock) WHERE g.id = v.id AND g.deleted_at IS NULL"

// UpdateGamesBatch updates only the provided games (which should already be
// filtered to changed rows by the caller) in a single SQL statement.
func (g *GameDAOImpl) UpdateGamesBatch(games []Game) error {
	if len(games) == 0 {
		return nil
	}
	logger := g.logger.With().Str("method", "UpdateGamesBatch").Logger()
	logger.Debug().Int("games", len(games)).Msg("batch updating games")

	var sb strings.Builder
	sb.WriteString("UPDATE game AS g SET game_time = v.game_time, quarter = v.quarter, game_clock = v.game_clock FROM (VALUES ")
	args := make([]interface{}, 0, len(games)*4)
	for i, game := range games {
		if i > 0 {
			sb.WriteString(", ")
		}
		fmt.Fprintf(&sb, "($%d::text, $%d::timestamptz, $%d::text, $%d::text)", len(args)+1, len(args)+2, len(args)+3, len(args)+4)
		args = append(args, game.ID, game.GameTime, game.Quarter, game.GameClock)
	}
	sb.WriteString(updateGamesBatchSuffix)

	if _, err := g.db.Exec(sb.String(), args...); err != nil {
		return errors.Join(err, ErrUpdateGames)
	}
	return nil
}

// language=sql
const getGameTeamQuarterScoreStmt = `select g.id, t.abbreviation, gqs.quarter, gqs.score
from game g
        inner join game_quarter_score gqs on g.id = gqs.game_id
         inner join team t on t.id = gqs.team_id
where g.game_time >= $1
  and g.deleted_at is null
  and gqs.deleted_at is null
`
const getGameTeamQuarterScoreOrderBy = " order by g.id, g.game_time, gqs.team_id, length(gqs.quarter), gqs.quarter"

func (g *GameDAOImpl) GetGameTeamQuarterScore(start time.Time, end *time.Time) ([]GameTeamQuarterScore, error) {

	logger := g.logger.With().Str("method", "GetGameTeamQuarterScore").Logger()
	logger.Debug().Msgf("getting games team quarter between %s and %s", start, end)

	args := []interface{}{start}
	stmt := getGameTeamQuarterScoreStmt
	if end != nil {
		stmt += " and g.game_time <= $2"
		args = append(args, end)
	}
	stmt += getGameTeamQuarterScoreOrderBy

	var quarterScores []GameTeamQuarterScore
	err := g.db.Select(&quarterScores, stmt, args...)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			logger.Debug().Msgf("No games for %s, %s, %s", start, end, err)
			return nil, errors.Join(err, ErrNoGames)
		}
		logger.Debug().Msgf("sql error: %s", err)
		return nil, errors.Join(err, ErrSqlError)
	}

	return quarterScores, nil
}
