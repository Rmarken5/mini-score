package repository

import (
	"database/sql"
	"errors"
	"github.com/jmoiron/sqlx"
	"github.com/rs/zerolog"
)

type TeamDAOImpl struct {
	logger zerolog.Logger
	db     *sqlx.DB
}

func NewTeamDAOImpl(logger zerolog.Logger, db *sqlx.DB) *TeamDAOImpl {
	return &TeamDAOImpl{
		logger: logger.With().Str("repo", "team").Logger(),
		db:     db,
	}
}

const getTeamByAbvStatement = `SELECT ID, NAME, ABBREVIATION, CREATED_AT, UPDATED_AT, DELETED_AT FROM TEAM WHERE ABBREVIATION = $1 AND DELETED_AT IS NULL`

func (t *TeamDAOImpl) GetTeamByAbv(abbv string) (*Team, error) {
	logger := t.logger.With().Str("method", "GetTeamByAbv").Logger()
	logger.Debug().Msgf("getting team for: %s", abbv)
	team := &Team{}
	err := t.db.Get(team, getTeamByAbvStatement, abbv)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			logger.Debug().Msgf("No team for %s, %s", abbv, err)
			return nil, errors.Join(err, ErrNoTeam)
		}
		logger.Debug().Msgf("sql error: %s", err)
		return nil, errors.Join(err, ErrSqlError)
	}

	return team, nil
}

const getAllTeamsStmt = `SELECT ID, NAME, ABBREVIATION, CREATED_AT, UPDATED_AT, DELETED_AT FROM TEAM WHERE DELETED_AT IS NULL `

func (t *TeamDAOImpl) GetAllTeams() ([]*Team, error) {
	logger := t.logger.With().Str("method", "GetAllTeams").Logger()
	logger.Debug().Msg("getting all teams")
	var teams []*Team
	err := t.db.Select(&teams, getAllTeamsStmt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			logger.Debug().Msgf("No teams %s", err)
			return nil, errors.Join(err, ErrNoTeam)
		}
		logger.Debug().Msgf("sql error: %s", err)
		return nil, errors.Join(err, ErrSqlError)
	}

	return teams, nil
}
