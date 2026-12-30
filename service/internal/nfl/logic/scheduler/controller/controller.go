package controller

import (
	"errors"
	"fmt"
	"github.com/jmoiron/sqlx"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/rest"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/scraper"
	"github.com/rs/zerolog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type (
	Controller interface {
		SyncSchedule() error
		KeepScheduleSynchronized(loopExiter <-chan bool, iterationInterval time.Duration)
		GetGamesBetweenDates(start time.Time, end time.Time) ([]repository.Game, error)
		GetGameInfo(gameID string) (scraper.GameInfo, error)
		UpdateGame(gameInfo scraper.GameInfo)
		FinalizeGame(gameInfo scraper.GameInfo)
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
	}
)

const (
	httpClientTimeout  = 15 * time.Second
	scoreboardCacheTTL = time.Second
)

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
	}
}
func (l *Logic) SyncSchedule() error {
	return l.syncSchedule()
}

func (l *Logic) KeepScheduleSynchronized(loopExiter <-chan bool, iterationInterval time.Duration) {
	logger := l.logger.With().Str("method", "KeepScheduleSynchronized").Logger()
	logger.Info().Msgf("Starting KeepScheduleSynchronized")

	for {
		select {
		case <-loopExiter:
			return
		case <-time.After(iterationInterval):
			logger.Info().Msgf("calling sync")
			if err := l.syncSchedule(); err != nil {
				logger.Info().Err(err).Msgf("error syncing schedule")
			}
		}
	}
}

func (l *Logic) syncSchedule() error {
	weeks, err := l.scrapper.FetchSchedule()
	if err != nil {
		return err
	}

	gameMap, err := l.scrapper.FetchGamesForWeeks(weeks)
	if err != nil {
		return err
	}
	for _, games := range gameMap {
		l.processGameMap(games)
	}
	return nil
}
func (l *Logic) processGameMap(games []scraper.Game) {
	logger := l.logger.With().Str("method", "processGameMap").Logger()
	for _, game := range games {
		if err := l.processGame(game); err != nil {
			logger.Info().Err(err).Fields(game).Msg("processing game")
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
		logger.Info().Err(err).Msgf("unable to convert from scraper game to repo game")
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
		logger.Info().Err(err).Msgf("unable to insert game with quarter scores")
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

	logger.Info().Msgf("getting games between: %s - %s", start, end)
	games, err := l.repo.GetGames(start, &end)
	if err != nil {
		logger.Error().Err(err).Msgf("error getting games")
		return nil, err
	}
	return games, err
}

func (l *Logic) GetGameInfo(gameID string) (scraper.GameInfo, error) {
	logger := l.logger.With().Str("method", "GetGameInfo").Logger()

	logger.Info().Msgf("Getting game info for: %s", gameID)
	return l.scrapper.FetchGameInfo(gameID)
}

func (l *Logic) UpdateGame(info scraper.GameInfo) {
	logger := l.logger.With().Str("method", "UpdateGame").Logger()
	if err := l.updateGameQuarterScore(info); err != nil {
		logger.Error().Err(err).Msgf("while trying to update game")
	}
	if err := l.updateGameClock(info.GameID); err != nil {
		logger.Error().Err(err).Msgf("while trying to update game clock")
	}
}

func (l *Logic) updateGameQuarterScore(gameInfo scraper.GameInfo) error {
	logger := l.logger.With().Str("method", "updateGameQuarterScore").Logger()
	l.logger.Info().Msgf("Updating game info for %s", gameInfo.GameID)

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
				logger.Info().Str("cache key", cacheKey).Msg("cache is current - skipping update")
				continue
			}
			logger.Info().Str("cache key", cacheKey).Msg("cache is not current - performing update")

			_, err = l.repo.GetQuarterScoreBy(gameInfoDAO.GameID, team.TeamAbbreviation, quarter)
			if err != nil {
				switch {
				case errors.Is(err, repository.ErrNoQuarterScore):
					logger.Info().Str("cache key", cacheKey).Msg("no quarter for team - performing insert")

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
				}
				continue
			}
			logger.Info().Str("cache key", cacheKey).Msg("quarter for team exists - performing update")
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
		logger.Info().Msgf("Cached clock :%s matches fetched clock :%s, skipping update", cachedClock, clock)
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
	for _, event := range response.Content.SBData.Events {
		if isGameIDMatch(gameID, event.UID) {
			ev = event
			break
		}
	}
	if ev.UID == "" {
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
		logger.Error().Err(err).Msgf("while trying to update game")
	}
	if err := l.repo.UpdateQuarterGameClock(gameInfo.GameID, "F", "Final"); err != nil {
		logger.Error().Err(err).Msgf("while trying to update game clock")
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
