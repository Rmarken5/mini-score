package controller

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/rest"
	"github.com/rs/zerolog"
)

const (
	defaultBackfillAttempts   = 3
	defaultBackfillRetryDelay = 250 * time.Millisecond
	defaultBackfillWorkers    = 4
	maxBackfillWorkers        = 8
	backfillQuarterChunkSize  = 250
	backfillDateLayout        = "20060102"
	backfillDisplayDateLayout = "2006-01-02"
)

var backfillLocation = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("EST", -5*60*60)
	}
	return loc
}()

// BackfillSummary reports the work performed by Logic.Backfill. When DryRun is
// enabled, the Inserted/Updated/Unchanged/QuarterRowsPrepared fields describe
// what would have been written.
type BackfillSummary struct {
	DatesScanned        int
	EventsSeen          int
	FinalGames          int
	GamesInserted       int
	GamesUpdated        int
	GamesUnchanged      int
	NonFinalSkipped     int
	UnknownTeamSkipped  int
	QuarterRowsPrepared int
	Errors              []string
}

type backfillDateResult struct {
	resp rest.ScoreboardResponse
	err  error
}

// Backfill fetches ESPN scoreboards for each American/New_York calendar date
// from through to (inclusive) and repairs completed NFL games in the database.
// It is idempotent: existing games are only updated when their status, clock,
// or start time differs from ESPN, and quarter scores are written through the
// conditional upsert path. Transient date fetch failures are retried and
// reported without preventing other dates from being applied. When DryRun is
// set no writes are performed, but the summary still counts would-be writes.
func (l *Logic) Backfill(ctx context.Context, from, to time.Time, workers int) (BackfillSummary, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	logger := l.logger.With().Str("method", "Backfill").Logger()

	summary := BackfillSummary{}
	dates, err := backfillDates(from, to)
	if err != nil {
		return summary, err
	}
	summary.DatesScanned = len(dates)

	workers = clampBackfillWorkers(workers)
	results := make([]backfillDateResult, len(dates))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				results[idx].resp, results[idx].err = l.fetchBackfillDate(ctx, dates[idx])
			}
		}()
	}
	for idx := range dates {
		jobs <- idx
	}
	close(jobs)
	wg.Wait()

	var errs []error
	var events []rest.Event
	for i, result := range results {
		if result.err != nil {
			dateStr := dates[i].Format(backfillDisplayDateLayout)
			message := fmt.Sprintf("fetch scoreboard for %s: %v", dateStr, result.err)
			summary.Errors = append(summary.Errors, message)
			errs = append(errs, fmt.Errorf("%s", message))
			logger.Error().Err(result.err).Str("date", dateStr).Msg("unable to fetch scoreboard for backfill date")
			continue
		}
		events = append(events, result.resp.AllEvents()...)
	}

	if len(events) == 0 {
		if len(errs) > 0 {
			return summary, errors.Join(errs...)
		}
		return summary, nil
	}

	startEastern := easternMidnight(from)
	endEastern := easternMidnight(to).AddDate(0, 0, 1)
	startUTC := startEastern.UTC()
	endUTC := endEastern.UTC()

	existingGames, err := l.repo.GetGames(startUTC, &endUTC)
	if err != nil && !errors.Is(err, repository.ErrNoGames) {
		return summary, fmt.Errorf("get games: %w", err)
	}
	existingByID := make(map[string]repository.Game, len(existingGames))
	for _, game := range existingGames {
		existingByID[game.ID] = game
	}

	teamCache := make(map[string]*repository.Team)
	var updates []repository.Game
	var pendingRows []repository.GameQuarterScore
	seenEvents := make(map[string]bool)

	for _, event := range events {
		eventKey := backfillEventKey(event)
		if eventKey != "" {
			if seenEvents[eventKey] {
				continue
			}
			seenEvents[eventKey] = true
		}
		summary.EventsSeen++

		info, ok := parseEvent(event)
		if !ok {
			logger.Debug().Str("event_id", event.ID).Msg("skipping event without teams")
			continue
		}
		if !isFinalBackfillEvent(event) {
			summary.NonFinalSkipped++
			continue
		}
		summary.FinalGames++

		rows, err := l.backfillQuarterRows(ctx, event, info)
		if err != nil {
			appendBackfillError(&summary, &errs, logger, info.id, err)
			continue
		}

		existing, existed := existingByID[info.id]
		if !existed {
			found, lookupErr := l.repo.GetGame(info.id)
			switch {
			case lookupErr == nil:
				existing = found
				existed = true
				existingByID[info.id] = found
			case errors.Is(lookupErr, repository.ErrNoGame):
				// Truly missing; inserted below.
			default:
				appendBackfillError(&summary, &errs, logger, info.id, fmt.Errorf("lookup game: %w", lookupErr))
				continue
			}
		}

		if existed {
			needsUpdate := existing.Quarter != statusFinalQuarter ||
				existing.GameClock != statusFinalDescription ||
				(!info.date.IsZero() && !existing.GameTime.Equal(info.date))
			if needsUpdate {
				targetTime := existing.GameTime
				if !info.date.IsZero() {
					targetTime = info.date
				}
				updates = append(updates, repository.Game{
					ID:        info.id,
					GameTime:  targetTime,
					Quarter:   statusFinalQuarter,
					GameClock: statusFinalDescription,
				})
				existing.Quarter = statusFinalQuarter
				existing.GameClock = statusFinalDescription
				existing.GameTime = targetTime
				existingByID[info.id] = existing
				summary.GamesUpdated++
				logger.Debug().Str("game_id", info.id).Time("game_time", targetTime).Msg("queueing backfill game update")
			} else {
				summary.GamesUnchanged++
			}
		} else {
			if info.date.IsZero() {
				appendBackfillError(&summary, &errs, logger, info.id, fmt.Errorf("event has no parsable date; skipping insert"))
				continue
			}
			game, baseRows, err := l.gameForEvent(info, desiredGameState{
				kind:    gameStateFinal,
				quarter: statusFinalQuarter,
				clock:   statusFinalDescription,
			}, teamCache)
			if err != nil {
				if errors.Is(err, repository.ErrNoTeam) {
					// Non-team events such as the Pro Bowl (AFC vs NFC) are
					// final on ESPN but have no franchise rows to attach to.
					summary.UnknownTeamSkipped++
					logger.Warn().Str("event_id", info.id).Str("away", info.awayAbv).Str("home", info.homeAbv).Msg("skipping final event with unknown team")
					continue
				}
				appendBackfillError(&summary, &errs, logger, info.id, err)
				continue
			}
			if !l.DryRun {
				if err := l.repo.InsertGameWithQuarterScores(game, baseRows); err != nil {
					appendBackfillError(&summary, &errs, logger, info.id, fmt.Errorf("insert game: %w", err))
					continue
				}
			}
			existingByID[game.ID] = game
			summary.GamesInserted++
			logger.Info().Str("game_id", game.ID).Str("away", info.awayAbv).Str("home", info.homeAbv).Msg("inserted missing final game during backfill")
		}

		pendingRows = append(pendingRows, rows...)
		summary.QuarterRowsPrepared += len(rows)
	}

	if !l.DryRun && len(updates) > 0 {
		if err := l.repo.UpdateGamesBatch(updates); err != nil {
			appendBackfillError(&summary, &errs, logger, "", fmt.Errorf("batch update games: %w", err))
		} else {
			logger.Info().Int("games", len(updates)).Msg("updated final games during backfill")
		}
	}

	if !l.DryRun && len(pendingRows) > 0 {
		for start := 0; start < len(pendingRows); start += backfillQuarterChunkSize {
			end := start + backfillQuarterChunkSize
			if end > len(pendingRows) {
				end = len(pendingRows)
			}
			if err := l.repo.UpsertQuarterScores(pendingRows[start:end]); err != nil {
				appendBackfillError(&summary, &errs, logger, "", fmt.Errorf("upsert quarter scores: %w", err))
			}
		}
	}

	logger.Info().
		Int("dates_scanned", summary.DatesScanned).
		Int("events_seen", summary.EventsSeen).
		Int("final_games", summary.FinalGames).
		Int("games_inserted", summary.GamesInserted).
		Int("games_updated", summary.GamesUpdated).
		Int("games_unchanged", summary.GamesUnchanged).
		Int("non_final_skipped", summary.NonFinalSkipped).
		Int("unknown_team_skipped", summary.UnknownTeamSkipped).
		Int("quarter_rows_prepared", summary.QuarterRowsPrepared).
		Int("errors", len(summary.Errors)).
		Bool("dry_run", l.DryRun).
		Msg("NFL backfill complete")

	if len(errs) > 0 {
		return summary, errors.Join(errs...)
	}
	return summary, nil
}

func appendBackfillError(summary *BackfillSummary, errs *[]error, logger zerolog.Logger, gameID string, err error) {
	wrapped := err
	if gameID != "" {
		wrapped = fmt.Errorf("game %s: %w", gameID, err)
	}
	summary.Errors = append(summary.Errors, wrapped.Error())
	*errs = append(*errs, wrapped)
	event := logger.Error().Err(err)
	if gameID != "" {
		event = event.Str("game_id", gameID)
	}
	event.Msg("backfill error")
}

func backfillDates(from, to time.Time) ([]time.Time, error) {
	start := easternMidnight(from)
	end := easternMidnight(to)
	if start.After(end) {
		return nil, fmt.Errorf("from date %s is after to date %s", start.Format(backfillDisplayDateLayout), end.Format(backfillDisplayDateLayout))
	}
	dates := make([]time.Time, 0, int(end.Sub(start)/(24*time.Hour))+1)
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		dates = append(dates, day)
	}
	return dates, nil
}

func easternMidnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, backfillLocation)
}

func clampBackfillWorkers(workers int) int {
	if workers <= 0 {
		return defaultBackfillWorkers
	}
	if workers > maxBackfillWorkers {
		return maxBackfillWorkers
	}
	return workers
}

func (l *Logic) fetchBackfillDate(ctx context.Context, date time.Time) (rest.ScoreboardResponse, error) {
	attempts := l.backfillAttempts
	if attempts <= 0 {
		attempts = defaultBackfillAttempts
	}
	delay := l.backfillRetryDelay
	if delay == 0 {
		delay = defaultBackfillRetryDelay
	} else if delay < 0 {
		delay = 0
	}
	dateStr := date.Format(backfillDateLayout)
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		resp, err := l.requester.GetScoreboardForDateContext(ctx, dateStr)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if attempt == attempts || ctx.Err() != nil {
			break
		}
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return rest.ScoreboardResponse{}, errors.Join(lastErr, ctx.Err())
			case <-timer.C:
			}
		} else if ctx.Err() != nil {
			return rest.ScoreboardResponse{}, errors.Join(lastErr, ctx.Err())
		}
	}
	return rest.ScoreboardResponse{}, fmt.Errorf("after %d attempt(s): %w", attempts, lastErr)
}

func backfillEventKey(event rest.Event) string {
	id := strings.TrimSpace(event.ID)
	if id == "" && event.UID != "" {
		id = event.UID[strings.LastIndex(event.UID, ":")+1:]
	}
	return id
}

func isFinalBackfillEvent(event rest.Event) bool {
	if event.Status.Type.Completed {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(event.Status.Type.Name), "STATUS_FINAL")
}

func (l *Logic) backfillQuarterRows(ctx context.Context, event rest.Event, info gameEvent) ([]repository.GameQuarterScore, error) {
	if rows, ok := validateBackfillRows(scoreboardQuarterScores(info.id, event, info), info); ok {
		return rows, nil
	}
	resp, err := l.requester.GetGameSummary(ctx, info.id)
	if err != nil {
		return nil, fmt.Errorf("linescores unusable and summary fetch failed: %w", err)
	}
	rows, ok := validateBackfillRows(summaryQuarterScores(info.id, resp), info)
	if !ok {
		return nil, fmt.Errorf("no usable linescores matching score %d-%d from scoreboard or summary", info.awayScore, info.homeScore)
	}
	return rows, nil
}

func scoreboardQuarterScores(gameID string, event rest.Event, info gameEvent) []repository.GameQuarterScore {
	if len(event.Competitions) == 0 {
		return nil
	}
	perTeam := map[string]map[int]int{
		info.awayAbv: {},
		info.homeAbv: {},
	}
	for _, competitor := range event.Competitions[0].Competitors {
		var team string
		switch strings.ToLower(strings.TrimSpace(competitor.HomeAway)) {
		case "away":
			team = info.awayAbv
		case "home":
			team = info.homeAbv
		default:
			continue
		}
		for i, line := range competitor.Linescores {
			period := line.Period
			if period <= 0 {
				period = i + 1
			}
			if period <= 0 {
				continue
			}
			score, err := strconv.Atoi(strings.TrimSpace(line.DisplayValue))
			if err != nil {
				score = 0
			}
			perTeam[team][period] = score
		}
	}
	return flattenQuarterScores(gameID, perTeam[info.awayAbv], perTeam[info.homeAbv], info.awayAbv, info.homeAbv)
}

func validateBackfillRows(rows []repository.GameQuarterScore, info gameEvent) ([]repository.GameQuarterScore, bool) {
	if len(rows) == 0 {
		return nil, false
	}
	perTeam := map[string]map[int]int{
		info.awayAbv: {},
		info.homeAbv: {},
	}
	for _, row := range rows {
		if row.TeamID != info.awayAbv && row.TeamID != info.homeAbv {
			continue
		}
		quarter, err := strconv.Atoi(strings.TrimSpace(row.Quarter))
		if err != nil || quarter <= 0 {
			continue
		}
		perTeam[row.TeamID][quarter] = row.Score
	}
	away := perTeam[info.awayAbv]
	home := perTeam[info.homeAbv]
	if len(away) == 0 || len(home) == 0 {
		return nil, false
	}
	if sumQuarterMap(away) != info.awayScore || sumQuarterMap(home) != info.homeScore {
		return nil, false
	}
	return flattenQuarterScores(info.id, away, home, info.awayAbv, info.homeAbv), true
}

func sumQuarterMap(quarters map[int]int) int {
	total := 0
	for _, score := range quarters {
		total += score
	}
	return total
}

func flattenQuarterScores(gameID string, away, home map[int]int, awayAbv, homeAbv string) []repository.GameQuarterScore {
	rows := make([]repository.GameQuarterScore, 0, len(away)+len(home))
	appendTeam := func(teamAbv string, quarters map[int]int) {
		periods := make([]int, 0, len(quarters))
		for period := range quarters {
			periods = append(periods, period)
		}
		sort.Ints(periods)
		for _, period := range periods {
			rows = append(rows, repository.GameQuarterScore{
				GameID:  gameID,
				TeamID:  teamAbv,
				Quarter: strconv.Itoa(period),
				Score:   quarters[period],
			})
		}
	}
	appendTeam(awayAbv, away)
	appendTeam(homeAbv, home)
	return rows
}
