package controller

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/rest"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/scraper"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/general"
	"github.com/rs/zerolog"
)

type (
	Controller interface {
		SyncSchedule() error
		SyncScheduleContext(ctx context.Context) error
		KeepScheduleSynchronized(loopExiter <-chan bool, iterationInterval time.Duration)
		KeepScheduleSynchronizedContext(ctx context.Context, iterationInterval time.Duration)
		GetGamesBetweenDates(start time.Time, end time.Time) ([]repository.Game, error)
		GetGameInfo(gameID string) (scraper.GameInfo, error)
		UpdateGame(gameInfo scraper.GameInfo)
		FinalizeGame(gameInfo scraper.GameInfo)
		Poll(ctx context.Context) error
	}

	Logic struct {
		logger               zerolog.Logger
		scrapper             scraper.ScheduleScraper
		repo                 repository.Repository
		requester            rest.Requester
		gameTeamQuarterCache map[string]int
		scoreCacheLock       sync.RWMutex
		clockCache           map[string]string
		clockCacheLock       sync.RWMutex
		scoreboardCache      rest.ScoreboardResponse
		scoreboardFetchedAt  time.Time
		scoreboardCacheLock  sync.Mutex
		now                  func() time.Time
		summaryCache         map[string]string
		summaryCacheLock     sync.Mutex

		// DryRun makes Backfill fetch, validate, and summarize without
		// performing any database writes.
		DryRun bool
		// backfillAttempts and backfillRetryDelay tune Backfill date fetch
		// retries; zero values use the defaults.
		backfillAttempts   int
		backfillRetryDelay time.Duration
	}
)

const (
	httpClientTimeout  = 15 * time.Second
	scoreboardCacheTTL = time.Second
)

const (
	statusFinalDescription = "Final"
	statusFinalQuarter     = "F"
)

type gameStateKind int

const (
	gameStateUnknown gameStateKind = iota
	gameStateScheduled
	gameStateLive
	gameStateFinal
	gameStateTerminal
)

type desiredGameState struct {
	kind    gameStateKind
	quarter string
	clock   string
}

func NewLogic(logger zerolog.Logger, db *sqlx.DB) *Logic {

	logger = logger.With().Str("service", "Logic").Logger()

	httpClient := &http.Client{Timeout: httpClientTimeout}
	s := scraper.New(httpClient)
	restRequester := rest.NewRequester(logger, httpClient)

	return &Logic{
		logger:               logger,
		scrapper:             s,
		repo:                 repository.NewRepository(logger, db),
		requester:            restRequester,
		gameTeamQuarterCache: make(map[string]int),
		clockCache:           make(map[string]string),
		summaryCache:         make(map[string]string),
	}
}

func (l *Logic) currentTime() time.Time {
	if l.now != nil {
		return l.now()
	}
	return time.Now()
}

func (l *Logic) SyncSchedule() error {
	return l.syncSchedule()
}

func (l *Logic) SyncScheduleContext(ctx context.Context) error {
	return l.syncScheduleContext(ctx)
}

func (l *Logic) KeepScheduleSynchronized(loopExiter <-chan bool, iterationInterval time.Duration) {
	logger := l.logger.With().Str("method", "KeepScheduleSynchronized").Logger()
	logger.Info().Msg("Starting KeepScheduleSynchronized")
	if iterationInterval <= 0 {
		iterationInterval = 24 * time.Hour
	}

	ticker := time.NewTicker(iterationInterval)
	defer ticker.Stop()
	for {
		select {
		case <-loopExiter:
			return
		case <-ticker.C:
			logger.Debug().Msg("calling sync")
			if err := l.syncSchedule(); err != nil {
				logger.Error().Err(err).Msg("error syncing schedule")
			}
		}
	}
}

func (l *Logic) KeepScheduleSynchronizedContext(ctx context.Context, iterationInterval time.Duration) {
	logger := l.logger.With().Str("method", "KeepScheduleSynchronizedContext").Logger()
	logger.Info().Msg("Starting KeepScheduleSynchronizedContext")
	if iterationInterval <= 0 {
		iterationInterval = 24 * time.Hour
	}

	ticker := time.NewTicker(iterationInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			logger.Debug().Msg("calling sync")
			if err := l.syncScheduleContext(ctx); err != nil {
				logger.Error().Err(err).Msg("error syncing schedule")
			}
		}
	}
}

func (l *Logic) syncSchedule() error {
	return l.syncScheduleContext(context.Background())
}

func (l *Logic) syncScheduleContext(ctx context.Context) error {
	logger := l.logger.With().Str("method", "syncSchedule").Logger()
	weeks, err := l.scrapper.FetchScheduleContext(ctx)
	if err != nil {
		return err
	}

	relevant := selectRelevantWeeks(weeks, l.currentTime())
	logger.Debug().Int("weeks_total", len(weeks)).Int("weeks_selected", len(relevant)).Msg("fetched schedule weeks")

	gameMap, err := l.scrapper.FetchGamesForWeeksContext(ctx, relevant)
	if err != nil {
		return err
	}
	for _, games := range gameMap {
		l.processGameMap(games)
	}
	return nil
}

// selectRelevantWeeks keeps only the active week and the following week so
// periodic schedule syncs do not fetch the entire season on every run.
func selectRelevantWeeks(weeks []scraper.Week, now time.Time) []scraper.Week {
	if len(weeks) == 0 {
		return nil
	}
	sorted := make([]scraper.Week, len(weeks))
	copy(sorted, weeks)
	sort.Sort(scraper.BySeasonType(sorted))

	active := -1
	for i, week := range sorted {
		if !now.Before(week.StartDate.Time) && now.Before(week.EndDate.Time) {
			active = i
			break
		}
	}
	if active == -1 {
		for i, week := range sorted {
			if !week.EndDate.Before(now) {
				active = i
				break
			}
		}
	}
	if active == -1 {
		active = len(sorted) - 1
	}
	end := active + 1
	if end >= len(sorted) {
		end = len(sorted) - 1
	}
	return sorted[active : end+1]
}

func (l *Logic) processGameMap(games []scraper.Game) {
	logger := l.logger.With().Str("method", "processGameMap").Logger()
	for _, game := range games {
		if err := l.processGame(game); err != nil {
			logger.Error().Err(err).Fields(game).Msg("processing game")
		}
	}
}

func (l *Logic) processGame(game scraper.Game) error {
	if err := validateScraperGame(game); err != nil {
		return err
	}

	repoGame, err := l.repo.GetGame(game.ID)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNoGame):
			return l.insertGame(game)
		}
		return err
	}
	return l.updateGameTime(game, repoGame)
}

func isUnknownAbbreviation(abbrev string) bool {
	trimmed := strings.TrimSpace(abbrev)
	return trimmed == "" || strings.EqualFold(trimmed, "TBD") || strings.EqualFold(trimmed, "UNKNOWN")
}

func validateScraperGame(game scraper.Game) error {
	if game.TBD {
		return fmt.Errorf("game %s is marked TBD", game.ID)
	}
	if len(game.Competitors) < 2 {
		return fmt.Errorf("game %s has %d competitors, expected at least 2", game.ID, len(game.Competitors))
	}
	if len(game.Teams) < 2 {
		return fmt.Errorf("game %s has %d teams, expected at least 2", game.ID, len(game.Teams))
	}
	for i, competitor := range game.Competitors[:2] {
		if isUnknownAbbreviation(competitor.Abbrev) {
			return fmt.Errorf("game %s has unknown competitor abbreviation %q at index %d", game.ID, competitor.Abbrev, i)
		}
	}
	for i, team := range game.Teams[:2] {
		if isUnknownAbbreviation(team.Abbrev) {
			return fmt.Errorf("game %s has unknown team abbreviation %q at index %d", game.ID, team.Abbrev, i)
		}
	}
	return nil
}

func (l *Logic) updateGameTime(game scraper.Game, repoGame repository.Game) error {
	layoutStr := "2006-01-02T15:04Z"
	gameTime, err := time.Parse(layoutStr, game.Date)
	if err != nil {
		return err
	}
	if !repoGame.GameTime.Equal(gameTime) {
		err := l.repo.UpdateGameTime(game.ID, gameTime)
		if err != nil {
			return err
		}
	}
	return nil
}

func (l *Logic) insertGame(game scraper.Game) error {
	logger := l.logger.With().Str("method", "insertGame").Logger()

	repoGame, err := l.fromScraperGameToRepo(game)
	if err != nil {
		logger.Error().Err(err).Msg("unable to convert from scraper game to repo game")
		return err
	}
	quarterScores := make([]repository.GameQuarterScore, 0, len(game.Teams)*4)
	for _, team := range game.Teams {
		for i := 0; i < 4; i++ {
			quarterScores = append(quarterScores, repository.GameQuarterScore{
				GameID:  game.ID,
				TeamID:  team.Abbrev,
				Quarter: strconv.Itoa(i + 1),
				Score:   0,
			})
		}
	}
	err = l.repo.InsertGameWithQuarterScores(repoGame, quarterScores)
	if err != nil {
		logger.Error().Err(err).Msg("unable to insert game with quarter scores")
		return err
	}
	return nil
}

func (l *Logic) fromScraperGameToRepo(game scraper.Game) (repository.Game, error) {

	layoutStr := "2006-01-02T15:04Z"
	gameTime, err := time.Parse(layoutStr, game.Date)
	if err != nil {
		return repository.Game{}, err
	}
	compOne := game.Competitors[0]
	compTwo := game.Competitors[1]

	teamOne, err := l.repo.GetTeamByAbv(compOne.Abbrev)
	if err != nil {
		return repository.Game{}, fmt.Errorf("unable to find team %q for game %s: %w", compOne.Abbrev, game.ID, err)
	}

	teamTwo, err := l.repo.GetTeamByAbv(compTwo.Abbrev)
	if err != nil {
		return repository.Game{}, fmt.Errorf("unable to find team %q for game %s: %w", compTwo.Abbrev, game.ID, err)
	}
	g := repository.Game{
		ID:        game.ID,
		GameTime:  gameTime,
		Quarter:   "",
		GameClock: "",
	}

	g.AwayTeam = teamOne.ID.String()
	g.HomeTeam = teamTwo.ID.String()
	if compOne.IsHome {
		g.HomeTeam = teamOne.ID.String()
		g.AwayTeam = teamTwo.ID.String()
	}

	return g, nil
}

func (l *Logic) GetGamesBetweenDates(start time.Time, end time.Time) ([]repository.Game, error) {
	logger := l.logger.With().Str("method", "GetGamesBetweenDates").Logger()

	logger.Debug().Msgf("getting games between: %s - %s", start, end)
	games, err := l.repo.GetGames(start, &end)
	if err != nil {
		logger.Error().Err(err).Msg("error getting games")
		return nil, err
	}
	return games, err
}

func (l *Logic) GetGameInfo(gameID string) (scraper.GameInfo, error) {
	logger := l.logger.With().Str("method", "GetGameInfo").Logger()

	logger.Debug().Msgf("Getting game info for: %s", gameID)
	return l.scrapper.FetchGameInfo(gameID)
}

func (l *Logic) UpdateGame(info scraper.GameInfo) {
	logger := l.logger.With().Str("method", "UpdateGame").Logger()
	if err := l.updateGameQuarterScore(info); err != nil {
		logger.Error().Err(err).Msg("while trying to update game")
	}
	if err := l.updateGameClock(info.GameID); err != nil {
		logger.Error().Err(err).Msg("while trying to update game clock")
	}
}

func (l *Logic) updateGameQuarterScore(gameInfo scraper.GameInfo) error {
	logger := l.logger.With().Str("method", "updateGameQuarterScore").Logger()
	logger.Debug().Msgf("Updating game info for %s", gameInfo.GameID)

	gameInfoDAO, err := dtoFromGameInfo(gameInfo)
	if err != nil {
		return err
	}

	for _, team := range gameInfoDAO.TeamScores {
		for i, score := range team.Score {
			quarter := strconv.Itoa(i + 1)
			var scoreNum int
			scoreNum, err := strconv.Atoi(score)
			if err != nil {
				scoreNum = 0
			}

			cacheKey := scoreCacheKey(gameInfoDAO.GameID, team.TeamAbbreviation, quarter)
			if l.isTeamQuarterCacheCurrent(cacheKey, scoreNum) {
				logger.Debug().Str("cache key", cacheKey).Msg("cache is current - skipping update")
				continue
			}
			logger.Debug().Str("cache key", cacheKey).Msg("cache is not current - performing update")

			_, err = l.repo.GetQuarterScoreBy(gameInfoDAO.GameID, team.TeamAbbreviation, quarter)
			if err != nil {
				switch {
				case errors.Is(err, repository.ErrNoQuarterScore):
					logger.Debug().Str("cache key", cacheKey).Msg("no quarter for team - performing insert")

					quarterScore := repository.GameQuarterScore{
						GameID:  gameInfoDAO.GameID,
						TeamID:  team.TeamAbbreviation,
						Quarter: quarter,
						Score:   scoreNum,
					}
					err := l.repo.InsertQuarterScore(quarterScore)
					if err != nil {
						logger.Error().Err(err).Msgf("while trying to insert game quarter score: %+v", quarterScore)
						continue
					}
				default:
					logger.Error().Err(err).Msg("while trying to get game quarter score.")
					continue
				}
				l.updateTeamQuarterCache(cacheKey, scoreNum)
				continue
			}
			logger.Debug().Str("cache key", cacheKey).Msg("quarter for team exists - performing update")
			err = l.repo.UpdateQuarterScore(scoreNum, gameInfoDAO.GameID, team.TeamAbbreviation, quarter)
			if err != nil {
				logger.Error().Err(err).Msg("while trying to update game quarter score.")
				continue
			}
			l.updateTeamQuarterCache(cacheKey, scoreNum)
		}
	}
	return nil
}

func dtoFromGameInfo(gameInfo scraper.GameInfo) (repository.GameScoreDTO, error) {
	var firstTeamLineScore []string
	var secondTeamLineScore []string

	if len(gameInfo.Tms) < 2 {
		return repository.GameScoreDTO{}, fmt.Errorf("not enough teams in info to process: %+v", gameInfo.Tms)
	}

	for _, score := range gameInfo.Tms[0].Linescores {
		firstTeamLineScore = append(firstTeamLineScore, score.DisplayValue)
	}

	for _, score := range gameInfo.Tms[1].Linescores {
		secondTeamLineScore = append(secondTeamLineScore, score.DisplayValue)
	}

	gameScore := repository.GameScoreDTO{
		GameID: gameInfo.GameID,
		TeamScores: []repository.ScoreDTO{
			{
				TeamAbbreviation: gameInfo.Tms[0].Abbrev,
				Score:            firstTeamLineScore,
			},
			{
				TeamAbbreviation: gameInfo.Tms[1].Abbrev,
				Score:            secondTeamLineScore,
			},
		},
	}

	return gameScore, nil
}

func (l *Logic) isTeamQuarterCacheCurrent(key string, score int) bool {
	l.scoreCacheLock.RLock()
	defer l.scoreCacheLock.RUnlock()
	if cacheScore, ok := l.gameTeamQuarterCache[key]; ok {
		return cacheScore == score
	}
	return false
}

func (l *Logic) updateTeamQuarterCache(key string, score int) {
	l.scoreCacheLock.Lock()
	defer l.scoreCacheLock.Unlock()
	l.gameTeamQuarterCache[key] = score
}

func (l *Logic) updateGameClock(gameID string) error {
	logger := l.logger.With().Str("method", "updateGameClock").Logger()

	clock, quarter, err := l.getClockAndPeriodForGameID(gameID)
	if err != nil {
		logger.Error().Err(err).Msgf("while getting game clock for gameID: %s", gameID)
		return err
	}

	cachedClock := l.clockCacheByGameID(gameID)
	if cachedClock == clock {
		logger.Debug().Msgf("Cached clock :%s matches fetched clock :%s, skipping update", cachedClock, clock)
		return nil
	}

	l.setClockCache(gameID, clock)

	err = l.repo.UpdateQuarterGameClock(gameID, quarter, clock)
	if err != nil {
		logger.Error().Err(err).Msgf("while updating game clock/quarter for gameID: %s", gameID)
		return err
	}
	return nil
}

func (l *Logic) setClockCache(gameID, clock string) {
	l.clockCacheLock.Lock()
	defer l.clockCacheLock.Unlock()
	l.clockCache[gameID] = clock
}

func (l *Logic) clockCacheByGameID(gameID string) string {
	l.clockCacheLock.RLock()
	defer l.clockCacheLock.RUnlock()
	return l.clockCache[gameID]
}

func (l *Logic) getScoreboard() (rest.ScoreboardResponse, error) {
	l.scoreboardCacheLock.Lock()
	defer l.scoreboardCacheLock.Unlock()

	if !l.scoreboardFetchedAt.IsZero() && time.Since(l.scoreboardFetchedAt) < scoreboardCacheTTL {
		return l.scoreboardCache, nil
	}

	resp, err := l.requester.GetScoreboard()
	if err != nil {
		return rest.ScoreboardResponse{}, err
	}
	l.scoreboardCache = resp
	l.scoreboardFetchedAt = time.Now()
	return resp, nil
}

func (l *Logic) getClockAndPeriodForGameID(gameID string) (string, string, error) {
	logger := l.logger.With().Str("method", "GetScheduleForGameID").Logger()
	resp, err := l.getScoreboard()
	if err != nil {
		logger.Error().Err(err).Msgf("While getting scoreboard for gameID: %s", gameID)
		return "", "", err
	}
	gameTime, period, err := l.getTimeAndPeriodFromScoreboard(gameID, resp)
	if err != nil {
		logger.Error().Err(err).Msgf("unable to get time for gameID: %s", gameID)
		return "", "", err
	}
	return gameTime, period, nil
}

func (l *Logic) getTimeAndPeriodFromScoreboard(gameID string, response rest.ScoreboardResponse) (string, string, error) {
	var ev rest.Event
	for _, event := range response.AllEvents() {
		if event.ID == gameID || isGameIDMatch(gameID, event.UID) {
			ev = event
			break
		}
	}
	if ev.ID == "" && ev.UID == "" {
		return "", "", fmt.Errorf("no match for game in scoreboard")
	}
	return ev.Status.DisplayClock, strconv.Itoa(ev.Status.Period), nil

}

func isGameIDMatch(gameID, gameUID string) bool {
	uid := gameUID[strings.LastIndex(gameUID, ":")+1:]
	return gameID == uid
}

func (l *Logic) FinalizeGame(gameInfo scraper.GameInfo) {
	logger := l.logger.With().Str("method", "FinalizeGame").Logger()
	defer l.clearGameClockCache(gameInfo.GameID)
	defer l.clearGameCache(gameInfo.GameID)

	if err := l.updateGameQuarterScore(gameInfo); err != nil {
		logger.Error().Err(err).Msg("while trying to update game")
	}
	if err := l.repo.UpdateQuarterGameClock(gameInfo.GameID, "F", "Final"); err != nil {
		logger.Error().Err(err).Msg("while trying to update game clock")
	}
}

func (l *Logic) clearGameClockCache(gameID string) {
	l.clockCacheLock.Lock()
	defer l.clockCacheLock.Unlock()
	delete(l.clockCache, gameID)
}

func scoreCacheKey(gameID, team, quarter string) string {
	return gameID + "|" + team + "|" + quarter
}

func (l *Logic) clearGameCache(gameID string) {
	l.scoreCacheLock.Lock()
	defer l.scoreCacheLock.Unlock()
	prefix := gameID + "|"
	for key := range l.gameTeamQuarterCache {
		if strings.HasPrefix(key, prefix) {
			delete(l.gameTeamQuarterCache, key)
		}
	}
}

// Poll fetches the scoreboard once and applies all game/schedule/score updates
// for the current NFL week. It is safe to call repeatedly; all writes are
// idempotent and only changed rows are written.
func (l *Logic) Poll(ctx context.Context) error {
	logger := l.logger.With().Str("method", "Poll").Logger()
	now := l.currentTime()
	start := general.StartTime(now)
	end := general.EndTime(now)
	logger.Debug().Time("week_start", start).Time("week_end", end).Msg("polling scoreboard")

	resp, err := l.requester.GetScoreboardContext(ctx)
	if err != nil {
		logger.Error().Err(err).Msg("unable to fetch scoreboard")
		return fmt.Errorf("fetch scoreboard: %w", err)
	}
	events := resp.AllEvents()
	if len(events) == 0 {
		logger.Debug().Msg("scoreboard contains no events")
		return nil
	}

	existingGames, err := l.repo.GetGames(start, &end)
	if err != nil && !errors.Is(err, repository.ErrNoGames) {
		logger.Error().Err(err).Msg("unable to load current games")
		return fmt.Errorf("get games: %w", err)
	}
	existingByID := make(map[string]repository.Game, len(existingGames))
	for _, game := range existingGames {
		existingByID[game.ID] = game
	}

	quarterScores, err := l.repo.GetGameTeamQuarterScore(start, &end)
	if err != nil && !errors.Is(err, repository.ErrNoGames) {
		logger.Error().Err(err).Msg("unable to load quarter scores")
		return fmt.Errorf("get quarter scores: %w", err)
	}
	storedScores := indexQuarterScores(quarterScores)

	type polledEvent struct {
		event      gameEvent
		existed    bool
		wasFinal   bool
		state      desiredGameState
		targetTime time.Time
		inserted   bool
	}

	teamCache := make(map[string]*repository.Team)
	plans := make([]polledEvent, 0, len(events))
	var updates []repository.Game
	var errs []error

	for _, event := range events {
		info, ok := parseEvent(event)
		if !ok {
			logger.Debug().Str("event_id", event.ID).Msg("skipping event without teams")
			continue
		}

		existing, existed := existingByID[info.id]
		inWindow := !info.date.IsZero() && !info.date.Before(start) && !info.date.After(end)
		if !existed && !inWindow {
			logger.Debug().Str("game_id", info.id).Time("game_time", info.date).Msg("skipping event outside current week")
			continue
		}

		state := desiredState(event, existing, existed)
		if state.kind == gameStateUnknown {
			logger.Debug().Str("game_id", info.id).Str("status", event.Status.Type.Name).Msg("skipping event with unmapped status")
			continue
		}

		targetTime := existing.GameTime
		if !info.date.IsZero() {
			targetTime = info.date
		}

		if !existed {
			if info.date.IsZero() {
				logger.Error().Str("game_id", info.id).Msg("event has no parsable date; skipping insert")
				continue
			}
			game, quarterRows, err := l.gameForEvent(info, state, teamCache)
			if err != nil {
				if errors.Is(err, repository.ErrNoTeam) {
					logger.Error().Err(err).Str("game_id", info.id).Str("away", info.awayAbv).Str("home", info.homeAbv).Msg("unknown team while inserting game")
				} else {
					logger.Error().Err(err).Str("game_id", info.id).Msg("unable to build game from scoreboard event")
				}
				errs = append(errs, err)
				continue
			}
			if err := l.repo.InsertGameWithQuarterScores(game, quarterRows); err != nil {
				logger.Error().Err(err).Str("game_id", info.id).Msg("unable to insert missing game")
				errs = append(errs, err)
				continue
			}
			logger.Info().Str("game_id", game.ID).Str("away", info.awayAbv).Str("home", info.homeAbv).Msg("inserted missing game from scoreboard")
			existing = game
			existed = true
			existingByID[game.ID] = game
			initializeStoredQuarterScores(storedScores, game.ID, info.awayAbv, info.homeAbv)
			plans = append(plans, polledEvent{
				event:      info,
				existed:    false,
				wasFinal:   false,
				state:      state,
				targetTime: targetTime,
				inserted:   true,
			})
			continue
		}

		if state.quarter != existing.Quarter || state.clock != existing.GameClock || (!info.date.IsZero() && !existing.GameTime.Equal(info.date)) {
			updates = append(updates, repository.Game{
				ID:        info.id,
				GameTime:  targetTime,
				Quarter:   state.quarter,
				GameClock: state.clock,
			})
			logTransition(logger, existing, state, info.id)
			logger.Debug().Str("game_id", info.id).Str("quarter", state.quarter).Str("clock", state.clock).Time("game_time", targetTime).Msg("queueing game update")
		}

		plans = append(plans, polledEvent{
			event:      info,
			existed:    true,
			wasFinal:   existing.Quarter == statusFinalQuarter,
			state:      state,
			targetTime: targetTime,
		})
	}

	if len(updates) > 0 {
		if err := l.repo.UpdateGamesBatch(updates); err != nil {
			logger.Error().Err(err).Int("games", len(updates)).Msg("unable to batch update games")
			errs = append(errs, err)
		} else {
			logger.Debug().Int("games", len(updates)).Msg("batch updated games")
		}
	}

	for _, plan := range plans {
		totalsKey := totalsCacheKey(plan.event.awayScore, plan.event.homeScore)
		if !l.summaryNeeded(plan.state.kind, plan.existed, plan.wasFinal, plan.event, storedScores) {
			continue
		}
		transitionedFinal := plan.state.kind == gameStateFinal && (!plan.existed || !plan.wasFinal)
		if cached, ok := l.summaryCacheValue(plan.event.id); ok && cached == totalsKey {
			if !transitionedFinal {
				logger.Debug().Str("game_id", plan.event.id).Str("totals", totalsKey).Msg("summary totals already fetched; skipping")
				continue
			}
			storedAway := storedTotal(storedScores, plan.event.id, plan.event.awayAbv)
			storedHome := storedTotal(storedScores, plan.event.id, plan.event.homeAbv)
			if storedAway == plan.event.awayScore && storedHome == plan.event.homeScore {
				logger.Debug().Str("game_id", plan.event.id).Str("totals", totalsKey).Msg("final summary totals already complete; skipping")
				continue
			}
		}

		if err := l.fetchAndApplySummary(ctx, logger, plan.event, storedScores); err != nil {
			logger.Error().Err(err).Str("game_id", plan.event.id).Msg("unable to fetch or apply game summary")
			errs = append(errs, err)
			continue
		}
		l.setSummaryCacheValue(plan.event.id, totalsKey)
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

type gameEvent struct {
	id        string
	date      time.Time
	awayAbv   string
	homeAbv   string
	awayScore int
	homeScore int
}

func parseEvent(event rest.Event) (gameEvent, bool) {
	id := strings.TrimSpace(event.ID)
	if id == "" && event.UID != "" {
		id = event.UID[strings.LastIndex(event.UID, ":")+1:]
	}
	if id == "" || len(event.Competitions) == 0 {
		return gameEvent{}, false
	}
	var awayAbv, homeAbv, awayScoreRaw, homeScoreRaw string
	for _, competitor := range event.Competitions[0].Competitors {
		abv := strings.TrimSpace(competitor.Team.Abbreviation)
		switch strings.ToLower(strings.TrimSpace(competitor.HomeAway)) {
		case "home":
			homeAbv = abv
			homeScoreRaw = competitor.Score
		case "away":
			awayAbv = abv
			awayScoreRaw = competitor.Score
		}
	}
	if isUnknownAbbreviation(awayAbv) || isUnknownAbbreviation(homeAbv) {
		return gameEvent{}, false
	}
	date, err := parseEventDate(event.Date)
	if err != nil {
		date = time.Time{}
	}
	awayScore, _ := strconv.Atoi(strings.TrimSpace(awayScoreRaw))
	homeScore, _ := strconv.Atoi(strings.TrimSpace(homeScoreRaw))
	return gameEvent{
		id:        id,
		date:      date,
		awayAbv:   awayAbv,
		homeAbv:   homeAbv,
		awayScore: awayScore,
		homeScore: homeScore,
	}, true
}

func parseEventDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, fmt.Errorf("empty date")
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC(), nil
	}
	if parsed, err := time.Parse("2006-01-02T15:04Z", value); err == nil {
		return parsed.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("unable to parse event date %q", value)
}

func desiredState(event rest.Event, existing repository.Game, existed bool) desiredGameState {
	statusType := event.Status.Type
	name := strings.ToUpper(strings.TrimSpace(statusType.Name))
	description := strings.TrimSpace(statusType.Description)
	state := strings.ToLower(strings.TrimSpace(statusType.State))

	var wanted desiredGameState
	switch {
	case statusType.Completed || name == "STATUS_FINAL" || strings.EqualFold(description, statusFinalDescription):
		wanted = desiredGameState{kind: gameStateFinal, quarter: statusFinalQuarter, clock: statusFinalDescription}
	case isTerminalStatus(name, description, state, statusType.Completed):
		clock := strings.TrimSpace(statusType.Detail)
		if clock == "" {
			clock = description
		}
		if clock == "" {
			clock = strings.TrimSpace(statusType.ShortDetail)
		}
		if clock == "" {
			clock = name
		}
		wanted = desiredGameState{kind: gameStateTerminal, quarter: "", clock: clock}
	case state == "in" || name == "STATUS_IN_PROGRESS":
		quarter := ""
		if event.Status.Period > 0 {
			quarter = strconv.Itoa(event.Status.Period)
		}
		wanted = desiredGameState{kind: gameStateLive, quarter: quarter, clock: event.Status.DisplayClock}
	case state == "pre" || name == "STATUS_SCHEDULED":
		wanted = desiredGameState{kind: gameStateScheduled, quarter: "", clock: ""}
	default:
		wanted = desiredGameState{kind: gameStateUnknown}
	}

	// Never overwrite a game that is already final with pregame/transient data.
	if existed && existing.Quarter == statusFinalQuarter && wanted.kind != gameStateFinal {
		return desiredGameState{kind: gameStateFinal, quarter: existing.Quarter, clock: existing.GameClock}
	}
	return wanted
}

func isTerminalStatus(name, description, state string, completed bool) bool {
	if completed {
		return false
	}
	switch name {
	case "STATUS_POSTPONED", "STATUS_CANCELED", "STATUS_CANCELLED", "STATUS_SUSPENDED",
		"STATUS_FORFEIT", "STATUS_DELAYED", "STATUS_RAIN_DELAY", "STATUS_LIGHTNING_DELAY":
		return true
	}
	switch strings.ToLower(description) {
	case "postponed", "canceled", "cancelled", "suspended", "forfeit", "delayed":
		return true
	}
	return state == "post"
}

func (l *Logic) gameForEvent(info gameEvent, state desiredGameState, teamCache map[string]*repository.Team) (repository.Game, []repository.GameQuarterScore, error) {
	awayTeam, err := l.lookupTeam(info.awayAbv, teamCache)
	if err != nil {
		return repository.Game{}, nil, fmt.Errorf("unable to find away team %q for game %s: %w", info.awayAbv, info.id, err)
	}
	homeTeam, err := l.lookupTeam(info.homeAbv, teamCache)
	if err != nil {
		return repository.Game{}, nil, fmt.Errorf("unable to find home team %q for game %s: %w", info.homeAbv, info.id, err)
	}
	game := repository.Game{
		ID:        info.id,
		GameTime:  info.date,
		Quarter:   state.quarter,
		GameClock: state.clock,
		AwayTeam:  awayTeam.ID.String(),
		HomeTeam:  homeTeam.ID.String(),
	}
	quarterScores := make([]repository.GameQuarterScore, 0, 8)
	for _, abbrev := range []string{info.awayAbv, info.homeAbv} {
		for q := 1; q <= 4; q++ {
			quarterScores = append(quarterScores, repository.GameQuarterScore{
				GameID:  info.id,
				TeamID:  abbrev,
				Quarter: strconv.Itoa(q),
				Score:   0,
			})
		}
	}
	return game, quarterScores, nil
}

func (l *Logic) lookupTeam(abbrev string, cache map[string]*repository.Team) (*repository.Team, error) {
	if team, ok := cache[abbrev]; ok {
		if team == nil {
			return nil, repository.ErrNoTeam
		}
		return team, nil
	}
	team, err := l.repo.GetTeamByAbv(abbrev)
	if err != nil {
		cache[abbrev] = nil
		return nil, err
	}
	cache[abbrev] = team
	return team, nil
}

func indexQuarterScores(scores []repository.GameTeamQuarterScore) map[string]map[string]map[string]int {
	index := make(map[string]map[string]map[string]int)
	for _, score := range scores {
		byTeam, ok := index[score.GameID]
		if !ok {
			byTeam = make(map[string]map[string]int)
			index[score.GameID] = byTeam
		}
		byQuarter, ok := byTeam[score.TeamAbbreviation]
		if !ok {
			byQuarter = make(map[string]int)
			byTeam[score.TeamAbbreviation] = byQuarter
		}
		value, err := strconv.Atoi(strings.TrimSpace(score.Score))
		if err != nil {
			value = 0
		}
		byQuarter[score.Quarter] = value
	}
	return index
}

func initializeStoredQuarterScores(stored map[string]map[string]map[string]int, gameID string, abvs ...string) {
	byTeam, ok := stored[gameID]
	if !ok {
		byTeam = make(map[string]map[string]int)
		stored[gameID] = byTeam
	}
	for _, abv := range abvs {
		byQuarter, ok := byTeam[abv]
		if !ok {
			byQuarter = make(map[string]int)
			byTeam[abv] = byQuarter
		}
		for q := 1; q <= 4; q++ {
			if _, exists := byQuarter[strconv.Itoa(q)]; !exists {
				byQuarter[strconv.Itoa(q)] = 0
			}
		}
	}
}

func storedTotal(stored map[string]map[string]map[string]int, gameID, teamAbv string) int {
	total := 0
	if byTeam, ok := stored[gameID]; ok {
		for _, score := range byTeam[teamAbv] {
			total += score
		}
	}
	return total
}

func (l *Logic) summaryNeeded(kind gameStateKind, existed, wasFinal bool, info gameEvent, stored map[string]map[string]map[string]int) bool {
	if kind != gameStateLive && kind != gameStateFinal {
		return false
	}
	if kind == gameStateFinal && (!existed || !wasFinal) {
		return true
	}
	storedAway := storedTotal(stored, info.id, info.awayAbv)
	storedHome := storedTotal(stored, info.id, info.homeAbv)
	return info.awayScore != storedAway || info.homeScore != storedHome
}

func totalsCacheKey(awayScore, homeScore int) string {
	return fmt.Sprintf("%d-%d", awayScore, homeScore)
}

func (l *Logic) summaryCacheValue(gameID string) (string, bool) {
	l.summaryCacheLock.Lock()
	defer l.summaryCacheLock.Unlock()
	if l.summaryCache == nil {
		return "", false
	}
	value, ok := l.summaryCache[gameID]
	return value, ok
}

func (l *Logic) setSummaryCacheValue(gameID, value string) {
	l.summaryCacheLock.Lock()
	defer l.summaryCacheLock.Unlock()
	if l.summaryCache == nil {
		l.summaryCache = make(map[string]string)
	}
	l.summaryCache[gameID] = value
}

func (l *Logic) fetchAndApplySummary(ctx context.Context, logger zerolog.Logger, info gameEvent, stored map[string]map[string]map[string]int) error {
	logger.Debug().Str("game_id", info.id).Int("away_score", info.awayScore).Int("home_score", info.homeScore).Msg("fetching game summary for linescores")
	resp, err := l.requester.GetGameSummary(ctx, info.id)
	if err != nil {
		return err
	}
	scores := summaryQuarterScores(info.id, resp)
	if len(scores) == 0 {
		return fmt.Errorf("summary for game %s contains no linescores", info.id)
	}

	changed := make([]repository.GameQuarterScore, 0, len(scores))
	for _, score := range scores {
		byTeam := stored[info.id]
		if byTeam == nil {
			byTeam = make(map[string]map[string]int)
			stored[info.id] = byTeam
		}
		byQuarter := byTeam[score.TeamID]
		if byQuarter == nil {
			byQuarter = make(map[string]int)
			byTeam[score.TeamID] = byQuarter
		}
		if existing, ok := byQuarter[score.Quarter]; ok && existing == score.Score {
			continue
		}
		changed = append(changed, score)
		byQuarter[score.Quarter] = score.Score
	}
	if len(changed) == 0 {
		logger.Debug().Str("game_id", info.id).Msg("summary linescores unchanged; skipping upsert")
		return nil
	}
	if err := l.repo.UpsertQuarterScores(changed); err != nil {
		return err
	}
	logger.Debug().Str("game_id", info.id).Int("rows", len(changed)).Msg("upserted quarter scores from summary")
	return nil
}

func summaryQuarterScores(gameID string, resp rest.SummaryResponse) []repository.GameQuarterScore {
	scores := make([]repository.GameQuarterScore, 0)
	if len(resp.Header.Competitions) == 0 {
		return scores
	}
	for _, competitor := range resp.Header.Competitions[0].Competitors {
		abv := strings.TrimSpace(competitor.Team.Abbreviation)
		if isUnknownAbbreviation(abv) {
			continue
		}
		for i, line := range competitor.Linescores {
			raw := strings.TrimSpace(line.DisplayValue)
			if raw == "" {
				continue
			}
			value, err := strconv.Atoi(raw)
			if err != nil {
				value = 0
			}
			scores = append(scores, repository.GameQuarterScore{
				GameID:  gameID,
				TeamID:  abv,
				Quarter: strconv.Itoa(i + 1),
				Score:   value,
			})
		}
	}
	return scores
}

func logTransition(logger zerolog.Logger, existing repository.Game, state desiredGameState, gameID string) {
	switch {
	case existing.Quarter != statusFinalQuarter && state.kind == gameStateFinal:
		logger.Info().Str("game_id", gameID).Msg("game transitioned to final")
	case existing.Quarter == "" && state.kind == gameStateLive:
		logger.Info().Str("game_id", gameID).Str("quarter", state.quarter).Msg("game started")
	case existing.Quarter != "" && existing.Quarter != statusFinalQuarter && (state.kind == gameStateTerminal || state.kind == gameStateScheduled):
		logger.Info().Str("game_id", gameID).Str("status", state.clock).Msg("game status changed")
	}
}
