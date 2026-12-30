package rest

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/general"
	"github.com/rs/zerolog"
)

const (
	gameTimeFormat    = "Mon, 3:04 PM"
	headingTimeFormat = "Jan 02 2006"

	defaultScoreboardCacheTTL = 2 * time.Second
	scoreboardCacheTTLEnv     = "NFL_SCOREBOARD_CACHE_TTL"
)

var _ ScoreboardFacade = &Controller{}

type (
	ScoreboardFacade interface {
		GetScoreboardForDate(date time.Time) (Scores, error)
	}

	Controller struct {
		logger   zerolog.Logger
		repo     repository.Repository
		cacheTTL time.Duration
		now      func() time.Time

		mu    sync.Mutex
		cache map[time.Time]scoreboardCacheEntry
	}

	scoreboardCacheEntry struct {
		scores    Scores
		expiresAt time.Time
	}

	score struct {
		gameID             string
		awayTeam, homeTeam team
		quarter            string
		gameClock          string
		startTime          time.Time
	}
	team struct {
		name   string
		scores []string
	}
	Scores []score

	ByGameTime Scores
)

func NewScoreboardFacade(logger zerolog.Logger, db *sqlx.DB) *Controller {
	return &Controller{
		logger:   logger,
		repo:     repository.NewRepository(logger, db),
		cacheTTL: scoreboardCacheTTLFromEnv(),
	}
}

func scoreboardCacheTTLFromEnv() time.Duration {
	raw := strings.TrimSpace(os.Getenv(scoreboardCacheTTLEnv))
	if raw == "" {
		return defaultScoreboardCacheTTL
	}
	if seconds, err := strconv.Atoi(raw); err == nil {
		if seconds <= 0 {
			return defaultScoreboardCacheTTL
		}
		return time.Duration(seconds) * time.Second
	}
	ttl, err := time.ParseDuration(raw)
	if err != nil || ttl <= 0 {
		return defaultScoreboardCacheTTL
	}
	return ttl
}

func (c *Controller) effectiveCacheTTL() time.Duration {
	if c.cacheTTL <= 0 {
		return defaultScoreboardCacheTTL
	}
	return c.cacheTTL
}

func (c *Controller) nowTime() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c *Controller) getCached(key time.Time, now time.Time) (Scores, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.cache[key]
	if !ok {
		return nil, false
	}
	if !now.Before(entry.expiresAt) {
		delete(c.cache, key)
		return nil, false
	}
	scores := make(Scores, len(entry.scores))
	copy(scores, entry.scores)
	return scores, true
}

func (c *Controller) putCached(key time.Time, scores Scores, now time.Time, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		c.cache = make(map[time.Time]scoreboardCacheEntry)
	}
	for k, entry := range c.cache {
		if !now.Before(entry.expiresAt) {
			delete(c.cache, k)
		}
	}
	cached := make(Scores, len(scores))
	copy(cached, scores)
	c.cache[key] = scoreboardCacheEntry{scores: cached, expiresAt: now.Add(ttl)}
}

// GetScoreboardForDate returns the NFL scoreboard for the Tuesday-Monday week
// containing date.
func (c *Controller) GetScoreboardForDate(date time.Time) (Scores, error) {
	logger := c.logger.With().Str("method", "GetScoreboardForDate").Logger()
	logger.Info().Msgf("getting scores at %s", date)

	start := general.StartTime(date)
	end := general.EndTime(date)

	ttl := c.effectiveCacheTTL()
	now := c.nowTime()
	if scores, ok := c.getCached(start, now); ok {
		return scores, nil
	}

	gqs, err := c.repo.GetGameTeamQuarterScore(start, &end)
	if err != nil {
		if errors.Is(err, repository.ErrNoGames) {
			logger.Info().Msg("no quarter scores found")
			gqs = nil
		} else {
			logger.Error().Err(err).Msg("while getting scores")
			return nil, fmt.Errorf("getting quarter scores: %w", err)
		}
	}

	games, err := c.repo.GetGamesWithTeamAbv(start, &end)
	if err != nil {
		if errors.Is(err, repository.ErrNoGames) {
			logger.Info().Msg("no games found")
			c.putCached(start, Scores{}, now, ttl)
			return make(Scores, 0), nil
		}
		logger.Error().Err(err).Msg("while getting games")
		return nil, fmt.Errorf("getting games: %w", err)
	}

	scores := buildScoreFromDB(gqs, games)
	sort.Sort(ByGameTime(scores))
	c.putCached(start, scores, now, ttl)

	return scores, nil
}

func buildScoreFromDB(gts []repository.GameTeamQuarterScore, games []repository.Game) Scores {
	type teamKey struct {
		gameID string
		team   string
	}

	byGameTeam := make(map[teamKey][]string, len(gts))
	for _, qs := range gts {
		key := teamKey{gameID: qs.GameID, team: qs.TeamAbbreviation}
		byGameTeam[key] = append(byGameTeam[key], qs.Score)
	}
	scoresFor := func(gameID, teamName string) []string {
		if teamScores, ok := byGameTeam[teamKey{gameID: gameID, team: teamName}]; ok {
			return teamScores
		}
		return []string{}
	}

	scores := make(Scores, 0, len(games))
	for _, g := range games {
		gameClock := g.GameClock
		if gameClock == "" {
			gameClock = g.GameTime.Local().Format(gameTimeFormat)
		}
		s := score{
			gameID: g.ID,
			awayTeam: team{
				name:   g.AwayTeam,
				scores: scoresFor(g.ID, g.AwayTeam),
			},
			homeTeam: team{
				name:   g.HomeTeam,
				scores: scoresFor(g.ID, g.HomeTeam),
			},
			quarter:   g.Quarter,
			gameClock: gameClock,
			startTime: g.GameTime,
		}

		scores = append(scores, s)
	}
	return scores
}

func (s Scores) PrintScoreboard(writer io.Writer, scoresDate time.Time, scoresPerLine int) error {
	sb := strings.Builder{}

	fmt.Fprintf(&sb, "%s\n", scoresDate.Format(headingTimeFormat))
	for i := 0; i < len(s); {
		diff := 0
		if scoresPerLine+i >= len(s) {
			diff = (scoresPerLine + i) - len(s)
		}
		upperBounds := (scoresPerLine + i) - diff

		if i > 0 {
			sb.WriteString("\n")
		}
		for _, score := range s[i:upperBounds] {
			sb.WriteString(score.buildTopAndBottomBoarder() + " ")
		}
		sb.WriteString("\n")
		for _, score := range s[i:upperBounds] {
			sb.WriteString(score.buildQuarterLine() + " ")
		}
		sb.WriteString("\n")
		for _, score := range s[i:upperBounds] {
			sb.WriteString(score.buildAwayLine() + " ")
		}
		sb.WriteString("\n")
		for _, score := range s[i:upperBounds] {
			sb.WriteString(score.buildGameClockLine() + " ")
		}
		sb.WriteString("\n")
		for _, score := range s[i:upperBounds] {
			sb.WriteString(score.buildHomeLine() + " ")
		}
		sb.WriteString("\n")
		for _, score := range s[i:upperBounds] {
			sb.WriteString(score.buildTopAndBottomBoarder() + " ")
		}
		i += scoresPerLine
	}

	_, err := writer.Write([]byte(sb.String()))
	if err != nil {
		return err
	}
	return nil
}

// PrintScoreboardCompact writes the date followed by one compact line per game
// sorted by start time: "AWAY@HOME AWAY_SCORE-HOME_SCORE STATUS".
func (s Scores) PrintScoreboardCompact(writer io.Writer, scoresDate time.Time) error {
	ordered := make(Scores, len(s))
	copy(ordered, s)
	sort.Sort(ByGameTime(ordered))

	sb := strings.Builder{}
	fmt.Fprintf(&sb, "%s\n", scoresDate.Format(headingTimeFormat))
	for _, sc := range ordered {
		awayScore := totalScore(sc.awayTeam.scores)
		homeScore := totalScore(sc.homeTeam.scores)
		fmt.Fprintf(&sb, "%s@%s %d-%d", sc.awayTeam.name, sc.homeTeam.name, awayScore, homeScore)
		if status := strings.TrimSpace(sc.compactStatus()); status != "" {
			sb.WriteString(" ")
			sb.WriteString(status)
		}
		sb.WriteString("\n")
	}

	_, err := io.WriteString(writer, sb.String())
	return err
}

func totalScore(scores []string) int {
	total := 0
	for _, val := range scores {
		iVal, err := strconv.Atoi(val)
		if err != nil {
			continue
		}
		total += iVal
	}
	return total
}

func (s score) compactStatus() string {
	switch {
	case s.quarter == "F":
		return "Final"
	case s.quarter != "":
		return "Q" + s.quarter + " " + s.gameClock
	default:
		return s.gameClock
	}
}

func (s score) buildQuarterLine() string {
	sb := strings.Builder{}
	fmt.Fprintf(&sb, "* %-3s", "Q")
	for i := range s.awayTeam.scores {
		fmt.Fprintf(&sb, "%3d", i+1)
	}
	fmt.Fprintf(&sb, "%5s", "")
	var gapSize = 2
	if len(s.awayTeam.scores)%2 == 0 {
		gapSize = 3
	}
	fmt.Fprintf(&sb, "%"+strconv.Itoa(gapSize)+"s", "*")
	return sb.String()
}

func (s score) buildAwayLine() string {
	sb := strings.Builder{}
	fmt.Fprintf(&sb, "* %-3s", s.awayTeam.name)
	var currentScore int
	for _, val := range s.awayTeam.scores {
		iVal, err := strconv.Atoi(val)
		if err != nil {
			iVal = 0
			// TODO log
		}
		currentScore += iVal
		fmt.Fprintf(&sb, "%3d", iVal)
	}
	fmt.Fprintf(&sb, "%5d", currentScore)
	var gapSize = 2
	if len(s.awayTeam.scores)%2 == 0 {
		gapSize = 3
	}
	fmt.Fprintf(&sb, "%"+strconv.Itoa(gapSize)+"s", "*")
	return sb.String()
}

func (s score) buildHomeLine() string {
	sb := strings.Builder{}
	fmt.Fprintf(&sb, "* %-3s", s.homeTeam.name)
	var currentScore int
	for _, val := range s.homeTeam.scores {
		iVal, err := strconv.Atoi(val)
		if err != nil {
			iVal = 0
			// TODO log
		}
		currentScore += iVal
		fmt.Fprintf(&sb, "%3d", iVal)
	}
	fmt.Fprintf(&sb, "%5d", currentScore)
	var gapSize = 2
	if len(s.homeTeam.scores)%2 == 0 {
		gapSize = 3
	}
	fmt.Fprintf(&sb, "%"+strconv.Itoa(gapSize)+"s", "*")
	return sb.String()
}

func (s score) buildGameClockLine() string {
	sb := strings.Builder{}
	if s.quarter == "F" {
		fmt.Fprintf(&sb, "* %-3s", s.quarter)
	} else {
		fmt.Fprintf(&sb, "* Q%-2s", s.quarter)
	}

	lineLen := 3*len(s.homeTeam.scores) + 5
	fmt.Fprintf(&sb, "%"+strconv.Itoa(lineLen)+"s", s.gameClock)

	var gapSize = 2
	if len(s.homeTeam.scores)%2 == 0 {
		gapSize = 3
	}
	fmt.Fprintf(&sb, "%"+strconv.Itoa(gapSize)+"s", "*")

	return sb.String()
}

func (s score) buildTopAndBottomBoarder() string {
	sb := strings.Builder{}
	lineLen := (10 + 3*len(s.awayTeam.scores)) / 2
	for i := 0; i < lineLen; i++ {
		sb.WriteString("* ")
	}

	sb.WriteString("* *")

	return sb.String()
}

func (b ByGameTime) Len() int {
	return len(b)
}

func (b ByGameTime) Swap(i, j int) { b[i], b[j] = b[j], b[i] }

func (b ByGameTime) Less(i, j int) bool {
	if b[i].startTime.Before(b[j].startTime) {
		return true
	} else if b[j].startTime.Before(b[i].startTime) {
		return false
	}
	return b[i].gameID < b[j].gameID
}
