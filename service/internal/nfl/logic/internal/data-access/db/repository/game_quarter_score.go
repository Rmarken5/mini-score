package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/rs/zerolog"
)

var _ GameQuarterScoreDAO = &GameQuarterScoreDAOImpl{}

type GameQuarterScoreDAOImpl struct {
	logger zerolog.Logger
	db     *sqlx.DB
}

func NewGameQuarterScoreDAOImpl(logger zerolog.Logger, db *sqlx.DB) *GameQuarterScoreDAOImpl {
	return &GameQuarterScoreDAOImpl{
		logger: logger.With().Str("repo", "GameQuarterScoreDAO").Logger(),
		db:     db,
	}
}

const getQuarterScoreByUniqueStmt = "select id, game_id, team_id, quarter, score, created_at, updated_at, deleted_at from game_quarter_score where game_id = $1 and team_id=(select id from team where abbreviation = $2) and quarter = $3;"

func (g *GameQuarterScoreDAOImpl) GetQuarterScoreBy(gameID string, teamAbv string, quarter string) (GameQuarterScore, error) {
	logger := g.logger.With().Str("method", "GetQuarterScoreBy").Logger()

	logger.Debug().Msgf("getting quarterScore for game: %s, team: %s, quarter: %s", gameID, teamAbv, quarter)
	var gqs = GameQuarterScore{}
	err := g.db.Get(&gqs, getQuarterScoreByUniqueStmt, gameID, teamAbv, quarter)
	if err != nil {
		logger.Error().Err(err).Msg("while getting quarter score")
		if errors.Is(err, sql.ErrNoRows) {
			return GameQuarterScore{}, errors.Join(err, ErrNoQuarterScore)
		}
		return GameQuarterScore{}, errors.Join(err, ErrSqlError)
	}

	return gqs, err
}

const insertQuarterScoreStmt = "insert into game_quarter_score (game_id, team_id, quarter, score, created_at, updated_at, deleted_at) values (:game_id, (select id from team where abbreviation = :team_id), :quarter, :score, :created_at, :updated_at, :deleted_at);"

func (g *GameQuarterScoreDAOImpl) InsertQuarterScore(quarterScore GameQuarterScore) error {
	logger := g.logger.With().Str("method", "InsertQuarterScore").Logger()
	logger.Debug().Msgf("inserting quarterScore: %+v", quarterScore)
	_, err := g.db.NamedExec(insertQuarterScoreStmt, &quarterScore)
	if err != nil {
		return errors.Join(fmt.Errorf("error inserting quarterScore: %+v. %w", quarterScore, err), ErrInsertQuarterScore)
	}

	return nil
}

const upsertQuarterScoresSuffix = " ON CONFLICT (game_id, team_id, quarter) DO UPDATE SET score = EXCLUDED.score, updated_at = NOW() WHERE game_quarter_score.score IS DISTINCT FROM EXCLUDED.score"

// UpsertQuarterScores inserts or updates the provided quarter scores in a single
// SQL statement. Rows whose score already matches are not updated.
func (g *GameQuarterScoreDAOImpl) UpsertQuarterScores(scores []GameQuarterScore) error {
	if len(scores) == 0 {
		return nil
	}
	logger := g.logger.With().Str("method", "UpsertQuarterScores").Logger()
	logger.Debug().Int("scores", len(scores)).Msg("upserting quarter scores")

	var sb strings.Builder
	sb.WriteString("INSERT INTO game_quarter_score (game_id, team_id, quarter, score) VALUES ")
	args := make([]interface{}, 0, len(scores)*4)
	for i, score := range scores {
		if i > 0 {
			sb.WriteString(", ")
		}
		fmt.Fprintf(&sb, "($%d, (SELECT id FROM team WHERE abbreviation = $%d), $%d, $%d)", len(args)+1, len(args)+2, len(args)+3, len(args)+4)
		args = append(args, score.GameID, score.TeamID, score.Quarter, score.Score)
	}
	sb.WriteString(upsertQuarterScoresSuffix)

	if _, err := g.db.Exec(sb.String(), args...); err != nil {
		return errors.Join(err, ErrInsertQuarterScore)
	}
	return nil
}

const updateScoreStmt = "UPDATE GAME_QUARTER_SCORE SET SCORE=$1 WHERE game_id=$2 AND team_id=(select id from team where abbreviation = $3) AND quarter = $4"

func (g *GameQuarterScoreDAOImpl) UpdateQuarterScore(score int, gameID string, teamAbv string, quarter string) error {
	logger := g.logger.With().Str("method", "UpdateQuarterScore").Logger()
	logger.Debug().Msgf("updating score GAME: %s, TEAM: %s, QUARTER: %s", gameID, teamAbv, quarter)

	res, err := g.db.Exec(updateScoreStmt, score, gameID, teamAbv, quarter)
	if err != nil {
		return errors.Join(err, ErrUpdateQuarterScore)
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return errors.Join(err, ErrUpdateQuarterScore)
	}
	if rows == 0 {
		return fmt.Errorf("quarter score for game %s, team %s, quarter %s not found: %w", gameID, teamAbv, quarter, errors.Join(ErrNoQuarterScore, ErrUpdateQuarterScore))
	}

	return nil
}
