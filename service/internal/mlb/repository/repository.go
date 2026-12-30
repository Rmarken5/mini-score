// Package repository provides database access for MLB games and inning
// scores. The worker writes hydrated MLB schedule snapshots here and the HTTP
// service reads them, mirroring the NFL ingestion/read separation.
package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	gameInsertColumns = 15
	listGamesStmt     = `SELECT id, game_time, status_code, detailed_state, away_team, home_team,
       away_score, home_score, away_hits, home_hits, away_errors, home_errors,
       current_inning, current_inning_ordinal, inning_half
FROM mlb_game
WHERE game_time >= $1 AND game_time < $2
ORDER BY game_time, id`

	listInningsStmt = `SELECT i.game_id, i.half, i.inning, i.runs
FROM mlb_inning_score i
         INNER JOIN mlb_game g ON g.id = i.game_id
WHERE g.game_time >= $1 AND g.game_time < $2
ORDER BY i.game_id, i.inning, i.half`
)

type (
	Game struct {
		ID                   string    `db:"id"`
		GameTime             time.Time `db:"game_time"`
		StatusCode           string    `db:"status_code"`
		DetailedState        string    `db:"detailed_state"`
		AwayTeam             string    `db:"away_team"`
		HomeTeam             string    `db:"home_team"`
		AwayScore            int       `db:"away_score"`
		HomeScore            int       `db:"home_score"`
		AwayHits             int       `db:"away_hits"`
		HomeHits             int       `db:"home_hits"`
		AwayErrors           int       `db:"away_errors"`
		HomeErrors           int       `db:"home_errors"`
		CurrentInning        int       `db:"current_inning"`
		CurrentInningOrdinal string    `db:"current_inning_ordinal"`
		InningHalf           string    `db:"inning_half"`
	}

	InningScore struct {
		GameID string `db:"game_id"`
		Half   string `db:"half"`
		Inning int    `db:"inning"`
		Runs   int    `db:"runs"`
	}

	Repository struct {
		db *sqlx.DB
	}
)

func New(db *sqlx.DB) *Repository {
	return &Repository{db: db}
}

// ListGames returns games with a start time in [start, end).
func (r *Repository) ListGames(ctx context.Context, start, end time.Time) ([]Game, error) {
	games := make([]Game, 0)
	if err := r.db.SelectContext(ctx, &games, listGamesStmt, start, end); err != nil {
		return nil, fmt.Errorf("listing mlb games: %w", err)
	}
	return games, nil
}

// ListInnings returns inning scores for games with a start time in [start, end).
func (r *Repository) ListInnings(ctx context.Context, start, end time.Time) ([]InningScore, error) {
	innings := make([]InningScore, 0)
	if err := r.db.SelectContext(ctx, &innings, listInningsStmt, start, end); err != nil {
		return nil, fmt.Errorf("listing mlb innings: %w", err)
	}
	return innings, nil
}

// UpsertGames writes the given games and replaces the inning scores for those
// games in a single transaction. Callers are expected to pass only changed
// games; unchanged rows are left untouched by the conditional upsert.
func (r *Repository) UpsertGames(ctx context.Context, games []Game, innings []InningScore) error {
	if len(games) == 0 {
		return nil
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin mlb upsert transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	gameSQL, gameArgs := buildGameUpsert(games)
	if _, err := tx.ExecContext(ctx, gameSQL, gameArgs...); err != nil {
		return fmt.Errorf("upserting mlb games: %w", err)
	}

	ids := make([]any, 0, len(games))
	idPlaceholders := make([]string, 0, len(games))
	for i := range games {
		ids = append(ids, games[i].ID)
		idPlaceholders = append(idPlaceholders, fmt.Sprintf("$%d", i+1))
	}
	deleteSQL := "DELETE FROM mlb_inning_score WHERE game_id IN (" + strings.Join(idPlaceholders, ", ") + ")"
	if _, err := tx.ExecContext(ctx, deleteSQL, ids...); err != nil {
		return fmt.Errorf("clearing mlb inning scores: %w", err)
	}

	if len(innings) > 0 {
		inningSQL, inningArgs := buildInningInsert(innings)
		if _, err := tx.ExecContext(ctx, inningSQL, inningArgs...); err != nil {
			return fmt.Errorf("inserting mlb inning scores: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing mlb upsert transaction: %w", err)
	}
	return nil
}

func buildGameUpsert(games []Game) (string, []any) {
	var sb strings.Builder
	args := make([]any, 0, len(games)*gameInsertColumns)
	sb.WriteString(`INSERT INTO mlb_game (id, game_time, status_code, detailed_state, away_team, home_team, away_score, home_score, away_hits, home_hits, away_errors, home_errors, current_inning, current_inning_ordinal, inning_half) VALUES `)

	for i, g := range games {
		if i > 0 {
			sb.WriteString(", ")
		}
		base := len(args)
		sb.WriteByte('(')
		for col := 0; col < gameInsertColumns; col++ {
			if col > 0 {
				sb.WriteString(", ")
			}
			fmt.Fprintf(&sb, "$%d", base+col+1)
		}
		sb.WriteByte(')')
		args = append(args,
			g.ID, g.GameTime, g.StatusCode, g.DetailedState, g.AwayTeam, g.HomeTeam,
			g.AwayScore, g.HomeScore, g.AwayHits, g.HomeHits, g.AwayErrors, g.HomeErrors,
			g.CurrentInning, g.CurrentInningOrdinal, g.InningHalf,
		)
	}

	sb.WriteString(` ON CONFLICT (id) DO UPDATE SET
 game_time = EXCLUDED.game_time,
 status_code = EXCLUDED.status_code,
 detailed_state = EXCLUDED.detailed_state,
 away_team = EXCLUDED.away_team,
 home_team = EXCLUDED.home_team,
 away_score = EXCLUDED.away_score,
 home_score = EXCLUDED.home_score,
 away_hits = EXCLUDED.away_hits,
 home_hits = EXCLUDED.home_hits,
 away_errors = EXCLUDED.away_errors,
 home_errors = EXCLUDED.home_errors,
 current_inning = EXCLUDED.current_inning,
 current_inning_ordinal = EXCLUDED.current_inning_ordinal,
 inning_half = EXCLUDED.inning_half,
 updated_at = NOW()
WHERE mlb_game.game_time IS DISTINCT FROM EXCLUDED.game_time
   OR mlb_game.status_code IS DISTINCT FROM EXCLUDED.status_code
   OR mlb_game.detailed_state IS DISTINCT FROM EXCLUDED.detailed_state
   OR mlb_game.away_team IS DISTINCT FROM EXCLUDED.away_team
   OR mlb_game.home_team IS DISTINCT FROM EXCLUDED.home_team
   OR mlb_game.away_score IS DISTINCT FROM EXCLUDED.away_score
   OR mlb_game.home_score IS DISTINCT FROM EXCLUDED.home_score
   OR mlb_game.away_hits IS DISTINCT FROM EXCLUDED.away_hits
   OR mlb_game.home_hits IS DISTINCT FROM EXCLUDED.home_hits
   OR mlb_game.away_errors IS DISTINCT FROM EXCLUDED.away_errors
   OR mlb_game.home_errors IS DISTINCT FROM EXCLUDED.home_errors
   OR mlb_game.current_inning IS DISTINCT FROM EXCLUDED.current_inning
   OR mlb_game.current_inning_ordinal IS DISTINCT FROM EXCLUDED.current_inning_ordinal
   OR mlb_game.inning_half IS DISTINCT FROM EXCLUDED.inning_half`)

	return sb.String(), args
}

func buildInningInsert(innings []InningScore) (string, []any) {
	var sb strings.Builder
	args := make([]any, 0, len(innings)*4)
	sb.WriteString(`INSERT INTO mlb_inning_score (game_id, half, inning, runs) VALUES `)
	for i, inning := range innings {
		if i > 0 {
			sb.WriteString(", ")
		}
		base := len(args)
		fmt.Fprintf(&sb, "($%d, $%d, $%d, $%d)", base+1, base+2, base+3, base+4)
		args = append(args, inning.GameID, inning.Half, inning.Inning, inning.Runs)
	}
	sb.WriteString(` ON CONFLICT (game_id, half, inning) DO UPDATE SET
 runs = EXCLUDED.runs,
 updated_at = NOW()
WHERE mlb_inning_score.runs IS DISTINCT FROM EXCLUDED.runs`)
	return sb.String(), args
}
