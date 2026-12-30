package facade

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/repository"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	_ ScoreFacade        = (*ScoreFacadeImpl)(nil)
	_ CompactScoreFacade = (*ScoreFacadeImpl)(nil)
)

type fakeReader struct {
	mu             sync.Mutex
	games          []repository.Game
	innings        []repository.InningScore
	listGamesErr   error
	listInningsErr error
	gamesCalled    bool
	inningsCalled  bool
	gotStart       time.Time
	gotEnd         time.Time
}

func (f *fakeReader) ListGames(_ context.Context, start, end time.Time) ([]repository.Game, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gamesCalled = true
	f.gotStart = start
	f.gotEnd = end
	return f.games, f.listGamesErr
}

func (f *fakeReader) ListInnings(_ context.Context, start, end time.Time) ([]repository.InningScore, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inningsCalled = true
	f.gotStart = start
	f.gotEnd = end
	return f.innings, f.listInningsErr
}

func testGame(id, away, home, status, detail string, gameTime time.Time, awayScore, homeScore int) repository.Game {
	return repository.Game{
		ID:                   id,
		GameTime:             gameTime,
		StatusCode:           status,
		DetailedState:        detail,
		AwayTeam:             away,
		HomeTeam:             home,
		AwayScore:            awayScore,
		HomeScore:            homeScore,
		AwayHits:             5,
		HomeHits:             7,
		AwayErrors:           0,
		HomeErrors:           1,
		CurrentInning:        9,
		CurrentInningOrdinal: "9th",
		InningHalf:           "Top",
	}
}

func TestScoreFacadeImpl_ProcessScores_AndCompactFromDatabase(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	finalTime := time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC)
	reader := &fakeReader{
		games: []repository.Game{
			testGame("2", "LAD", "SF", "F", "Final", finalTime.Add(3*time.Hour), 3, 2),
			testGame("1", "NYM", "WSH", "F", "Final", finalTime, 0, 1),
		},
		innings: []repository.InningScore{
			{GameID: "1", Half: "home", Inning: 2, Runs: 1},
			{GameID: "1", Half: "away", Inning: 1, Runs: 0},
			{GameID: "1", Half: "home", Inning: 1, Runs: 0},
			{GameID: "2", Half: "away", Inning: 1, Runs: 3},
			{GameID: "2", Half: "home", Inning: 1, Runs: 2},
		},
	}
	facade := newScoreFacadeWithReader(zerolog.Nop(), reader)

	pretty, err := facade.ProcessScores(context.Background(), date)
	require.NoError(t, err)
	assert.Contains(t, pretty, "NYM")
	assert.Contains(t, pretty, "WSH")
	assert.Contains(t, pretty, "LAD")
	assert.Contains(t, pretty, "SF")
	// 2024-07-04 is EDT (UTC-4): the Eastern day runs 04:00Z to 04:00Z.
	assert.True(t, reader.gotStart.Equal(time.Date(2024, time.July, 4, 4, 0, 0, 0, time.UTC)), "got start %s", reader.gotStart)
	assert.True(t, reader.gotEnd.Equal(time.Date(2024, time.July, 5, 4, 0, 0, 0, time.UTC)), "got end %s", reader.gotEnd)

	compact, err := facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, "Jul, 04 2024\nNYM@WSH 0-1 Final\nLAD@SF 3-2 Final\n", compact)
	assert.Less(t, indexOf(compact, "NYM@WSH"), indexOf(compact, "LAD@SF"))
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestScoreFacadeImpl_CompactLiveAndScheduled(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	liveTime := time.Date(2024, time.July, 4, 18, 0, 0, 0, time.UTC)
	scheduledTime := time.Date(2024, time.July, 4, 23, 5, 0, 0, time.UTC)
	live := testGame("10", "MIA", "PHI", "I", "In Progress", liveTime, 2, 3)
	live.CurrentInning = 7
	live.CurrentInningOrdinal = "7th"
	live.InningHalf = "Top"
	scheduled := testGame("11", "BOS", "NYY", "S", "Scheduled", scheduledTime, 0, 0)
	scheduled.CurrentInning = 0
	scheduled.CurrentInningOrdinal = ""
	scheduled.InningHalf = ""

	reader := &fakeReader{games: []repository.Game{live, scheduled}}
	facade := newScoreFacadeWithReader(zerolog.Nop(), reader)

	compact, err := facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, "Jul, 04 2024\nMIA@PHI 2-3 Top 7th\nBOS@NYY 0-0 7:05 PM\n", compact)
}

func TestScoreFacadeImpl_NoGames(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	reader := &fakeReader{}
	facade := newScoreFacadeWithReader(zerolog.Nop(), reader)

	out, err := facade.ProcessScores(context.Background(), date)
	require.NoError(t, err)
	assert.Contains(t, out, "Jul, 04 2024")
	assert.False(t, reader.inningsCalled, "innings should not be queried when there are no games")

	compact, err := facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, "Jul, 04 2024\n", compact)
}

func TestScoreFacadeImpl_ErrorsPropagate(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)

	t.Run("list games", func(t *testing.T) {
		sentinel := errors.New("db down")
		facade := newScoreFacadeWithReader(zerolog.Nop(), &fakeReader{listGamesErr: sentinel})
		_, err := facade.ProcessScores(context.Background(), date)
		require.ErrorIs(t, err, sentinel)
		_, err = facade.ProcessScoresCompact(context.Background(), date)
		require.ErrorIs(t, err, sentinel)
	})

	t.Run("list innings", func(t *testing.T) {
		sentinel := errors.New("innings down")
		reader := &fakeReader{
			games:          []repository.Game{testGame("1", "NYM", "WSH", "F", "Final", time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC), 0, 1)},
			listInningsErr: sentinel,
		}
		facade := newScoreFacadeWithReader(zerolog.Nop(), reader)
		_, err := facade.ProcessScores(context.Background(), date)
		require.ErrorIs(t, err, sentinel)
	})
}

func TestScoreFromGame_BuildsOrderedInningsAndStats(t *testing.T) {
	gameTime := time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC)
	game := testGame("99", "NYM", "WSH", "I", "In Progress", gameTime, 2, 3)
	game.CurrentInning = 3
	game.CurrentInningOrdinal = "3rd"
	game.InningHalf = "Bottom"
	innings := []repository.InningScore{
		{GameID: "99", Half: "home", Inning: 3, Runs: 2},
		{GameID: "99", Half: "away", Inning: 1, Runs: 1},
		{GameID: "99", Half: "away", Inning: 3, Runs: 1},
		{GameID: "99", Half: "home", Inning: 1, Runs: 1},
		{GameID: "99", Half: "home", Inning: 2, Runs: 0},
		{GameID: "99", Half: "away", Inning: 2, Runs: 0},
	}

	score := scoreFromGame(game, innings)
	assert.Equal(t, 99, score.GamePk)
	assert.Equal(t, "NYM", score.GameData.Teams.Away.Abbreviation)
	assert.Equal(t, "WSH", score.GameData.Teams.Home.Abbreviation)
	assert.Equal(t, "1:05", score.GameData.DateTime.Time)
	assert.Equal(t, "PM", score.GameData.DateTime.AMPM)
	assert.Equal(t, "I", score.GameData.Status.StatusCode)
	assert.Equal(t, "In Progress", score.GameData.Status.DetailedState)
	assert.Equal(t, 3, score.LiveData.Linescore.CurrentInning)
	assert.Equal(t, "3rd", score.LiveData.Linescore.CurrentInningOrdinal)
	assert.Equal(t, "Bottom", score.LiveData.Linescore.InningHalf)
	assert.Equal(t, 2, score.LiveData.Linescore.Teams.Away.Runs)
	assert.Equal(t, 3, score.LiveData.Linescore.Teams.Home.Runs)
	assert.Equal(t, 5, score.LiveData.Linescore.Teams.Away.Hits)
	assert.Equal(t, 7, score.LiveData.Linescore.Teams.Home.Hits)
	require.Len(t, score.LiveData.Linescore.Innings, 3)
	assert.Equal(t, []int{1, 2, 3}, []int{
		score.LiveData.Linescore.Innings[0].Num,
		score.LiveData.Linescore.Innings[1].Num,
		score.LiveData.Linescore.Innings[2].Num,
	})
	assert.Equal(t, 1, score.LiveData.Linescore.Innings[0].Away.Runs)
	assert.Equal(t, 1, score.LiveData.Linescore.Innings[0].Home.Runs)
	assert.Equal(t, 0, score.LiveData.Linescore.Innings[1].Away.Runs)
	assert.Equal(t, 2, score.LiveData.Linescore.Innings[2].Home.Runs)
}

func TestMLBDayWindow_UsesEasternCalendarDay(t *testing.T) {
	// January is EST (UTC-5).
	start, end := mlbDayWindow(time.Date(2024, time.January, 15, 0, 0, 0, 0, time.UTC))
	assert.True(t, start.Equal(time.Date(2024, time.January, 15, 5, 0, 0, 0, time.UTC)), "got start %s", start)
	assert.True(t, end.Equal(time.Date(2024, time.January, 16, 5, 0, 0, 0, time.UTC)), "got end %s", end)
}
