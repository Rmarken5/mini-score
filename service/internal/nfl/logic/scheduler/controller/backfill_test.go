package controller

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/rest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func linescores(values ...int) []rest.Linescore {
	out := make([]rest.Linescore, 0, len(values))
	for i, value := range values {
		out = append(out, rest.Linescore{
			DisplayValue: strconv.Itoa(value),
			Value:        float64(value),
			Period:       i + 1,
		})
	}
	return out
}

func setCompetitorLinescores(event *rest.Event, homeAway string, scores []rest.Linescore) {
	for i := range event.Competitions[0].Competitors {
		if event.Competitions[0].Competitors[i].HomeAway == homeAway {
			event.Competitions[0].Competitors[i].Linescores = scores
			return
		}
	}
}

func finalBackfillEvent(eventTime time.Time, id, homeAbv, awayAbv string, homeScore, awayScore int, homeLines, awayLines []rest.Linescore) rest.Event {
	event := scheduleEvent(id, eventTime.Format(time.RFC3339), homeAbv, awayAbv, strconv.Itoa(homeScore), strconv.Itoa(awayScore))
	setEventStatus(&event, "STATUS_FINAL", "post", "Final", "Final", "0:00", 4, true)
	setCompetitorLinescores(&event, "home", homeLines)
	setCompetitorLinescores(&event, "away", awayLines)
	return event
}

func expectedBUFBALRows(gameID string) []repository.GameQuarterScore {
	return []repository.GameQuarterScore{
		{GameID: gameID, TeamID: "BUF", Quarter: "1", Score: 10},
		{GameID: gameID, TeamID: "BUF", Quarter: "2", Score: 6},
		{GameID: gameID, TeamID: "BUF", Quarter: "3", Score: 7},
		{GameID: gameID, TeamID: "BUF", Quarter: "4", Score: 13},
		{GameID: gameID, TeamID: "BAL", Quarter: "1", Score: 7},
		{GameID: gameID, TeamID: "BAL", Quarter: "2", Score: 0},
		{GameID: gameID, TeamID: "BAL", Quarter: "3", Score: 3},
		{GameID: gameID, TeamID: "BAL", Quarter: "4", Score: 0},
	}
}

func TestScoreboardQuarterScores_RegulationAndOvertime(t *testing.T) {
	eventTime := time.Date(2026, time.November, 1, 18, 0, 0, 0, time.UTC)
	event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "BAL", "BUF", "10", "36")
	setCompetitorLinescores(&event, "away", linescores(10, 6, 7, 13))
	setCompetitorLinescores(&event, "home", linescores(7, 0, 3, 0))
	info := gameEvent{id: "g1", awayAbv: "BUF", homeAbv: "BAL", awayScore: 36, homeScore: 10}

	assert.Equal(t, expectedBUFBALRows("g1"), scoreboardQuarterScores("g1", event, info))

	// Overtime periods 5 and 6 must be preserved as extra quarter rows.
	otEvent := scheduleEvent("g2", eventTime.Format(time.RFC3339), "KC", "PHI", "31", "34")
	setCompetitorLinescores(&otEvent, "away", []rest.Linescore{
		{DisplayValue: "7", Value: 7, Period: 1},
		{DisplayValue: "7", Value: 7, Period: 2},
		{DisplayValue: "7", Value: 7, Period: 3},
		{DisplayValue: "0", Value: 0, Period: 4},
		{DisplayValue: "6", Value: 6, Period: 5},
		{DisplayValue: "7", Value: 7, Period: 6},
	})
	setCompetitorLinescores(&otEvent, "home", []rest.Linescore{
		{DisplayValue: "7", Value: 7, Period: 1},
		{DisplayValue: "7", Value: 7, Period: 2},
		{DisplayValue: "7", Value: 7, Period: 3},
		{DisplayValue: "0", Value: 0, Period: 4},
		{DisplayValue: "3", Value: 3, Period: 5},
		{DisplayValue: "7", Value: 7, Period: 6},
	})
	otInfo := gameEvent{id: "g2", awayAbv: "PHI", homeAbv: "KC", awayScore: 34, homeScore: 31}
	assert.Equal(t, []repository.GameQuarterScore{
		{GameID: "g2", TeamID: "PHI", Quarter: "1", Score: 7},
		{GameID: "g2", TeamID: "PHI", Quarter: "2", Score: 7},
		{GameID: "g2", TeamID: "PHI", Quarter: "3", Score: 7},
		{GameID: "g2", TeamID: "PHI", Quarter: "4", Score: 0},
		{GameID: "g2", TeamID: "PHI", Quarter: "5", Score: 6},
		{GameID: "g2", TeamID: "PHI", Quarter: "6", Score: 7},
		{GameID: "g2", TeamID: "KC", Quarter: "1", Score: 7},
		{GameID: "g2", TeamID: "KC", Quarter: "2", Score: 7},
		{GameID: "g2", TeamID: "KC", Quarter: "3", Score: 7},
		{GameID: "g2", TeamID: "KC", Quarter: "4", Score: 0},
		{GameID: "g2", TeamID: "KC", Quarter: "5", Score: 3},
		{GameID: "g2", TeamID: "KC", Quarter: "6", Score: 7},
	}, scoreboardQuarterScores("g2", otEvent, otInfo))
}

func TestScoreboardQuarterScores_InvalidBlankAndPeriodFallback(t *testing.T) {
	eventTime := time.Date(2026, time.November, 1, 18, 0, 0, 0, time.UTC)
	event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "BAL", "BUF", "7", "7")
	setCompetitorLinescores(&event, "away", []rest.Linescore{
		{DisplayValue: "3", Value: 3, Period: 0},
		{DisplayValue: "4", Value: 4, Period: 0},
	})
	setCompetitorLinescores(&event, "home", []rest.Linescore{
		{DisplayValue: "", Value: 5, Period: 1},
		{DisplayValue: "bad", Value: 5, Period: 2},
		{DisplayValue: "7", Value: 7, Period: 0},
	})
	info := gameEvent{id: "g1", awayAbv: "BUF", homeAbv: "BAL", awayScore: 7, homeScore: 7}

	assert.Equal(t, []repository.GameQuarterScore{
		{GameID: "g1", TeamID: "BUF", Quarter: "1", Score: 3},
		{GameID: "g1", TeamID: "BUF", Quarter: "2", Score: 4},
		{GameID: "g1", TeamID: "BAL", Quarter: "1", Score: 0},
		{GameID: "g1", TeamID: "BAL", Quarter: "2", Score: 0},
		{GameID: "g1", TeamID: "BAL", Quarter: "3", Score: 7},
	}, scoreboardQuarterScores("g1", event, info))
}

func TestLogic_BackfillQuarterRowsFallbackToSummary(t *testing.T) {
	t.Run("missing linescores uses summary", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		logic, _, mockRequester := newPollLogic(t, ctrl)
		eventTime := time.Date(2026, time.November, 1, 18, 0, 0, 0, time.UTC)
		event := finalBackfillEvent(eventTime, "g1", "BAL", "BUF", 10, 36, nil, nil)
		info := gameEvent{id: "g1", awayAbv: "BUF", homeAbv: "BAL", awayScore: 36, homeScore: 10}
		summary := testSummaryResponse(t, `{"header":{"competitions":[{"competitors":[
			{"homeAway":"home","score":"10","team":{"abbreviation":"BAL"},"linescores":[{"displayValue":"7"},{"displayValue":"0"},{"displayValue":"3"},{"displayValue":"0"}]},
			{"homeAway":"away","score":"36","team":{"abbreviation":"BUF"},"linescores":[{"displayValue":"10"},{"displayValue":"6"},{"displayValue":"7"},{"displayValue":"13"}]}
		]}]}}`)
		mockRequester.EXPECT().GetGameSummary(gomock.Any(), "g1").Return(summary, nil)

		rows, err := logic.backfillQuarterRows(context.Background(), event, info)
		require.NoError(t, err)
		assert.Equal(t, expectedBUFBALRows("g1"), rows)
	})

	t.Run("sum mismatch uses summary", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		logic, _, mockRequester := newPollLogic(t, ctrl)
		eventTime := time.Date(2026, time.November, 1, 18, 0, 0, 0, time.UTC)
		event := finalBackfillEvent(eventTime, "g1", "BAL", "BUF", 10, 36, linescores(7, 0, 0, 0), linescores(10, 6, 7, 0))
		info := gameEvent{id: "g1", awayAbv: "BUF", homeAbv: "BAL", awayScore: 36, homeScore: 10}
		summary := testSummaryResponse(t, `{"header":{"competitions":[{"competitors":[
			{"homeAway":"home","score":"10","team":{"abbreviation":"BAL"},"linescores":[{"displayValue":"7"},{"displayValue":"0"},{"displayValue":"3"},{"displayValue":"0"}]},
			{"homeAway":"away","score":"36","team":{"abbreviation":"BUF"},"linescores":[{"displayValue":"10"},{"displayValue":"6"},{"displayValue":"7"},{"displayValue":"13"}]}
		]}]}}`)
		mockRequester.EXPECT().GetGameSummary(gomock.Any(), "g1").Return(summary, nil)

		rows, err := logic.backfillQuarterRows(context.Background(), event, info)
		require.NoError(t, err)
		assert.Equal(t, expectedBUFBALRows("g1"), rows)
	})

	t.Run("summary still mismatched returns error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		logic, _, mockRequester := newPollLogic(t, ctrl)
		eventTime := time.Date(2026, time.November, 1, 18, 0, 0, 0, time.UTC)
		event := finalBackfillEvent(eventTime, "g1", "BAL", "BUF", 10, 36, nil, nil)
		info := gameEvent{id: "g1", awayAbv: "BUF", homeAbv: "BAL", awayScore: 36, homeScore: 10}
		summary := testSummaryResponse(t, `{"header":{"competitions":[{"competitors":[
			{"homeAway":"home","score":"10","team":{"abbreviation":"BAL"},"linescores":[{"displayValue":"7"},{"displayValue":"0"},{"displayValue":"3"},{"displayValue":"0"}]},
			{"homeAway":"away","score":"36","team":{"abbreviation":"BUF"},"linescores":[{"displayValue":"10"},{"displayValue":"6"},{"displayValue":"7"},{"displayValue":"0"}]}
		]}]}}`)
		mockRequester.EXPECT().GetGameSummary(gomock.Any(), "g1").Return(summary, nil)

		_, err := logic.backfillQuarterRows(context.Background(), event, info)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no usable linescores")
	})

	t.Run("summary fetch error is returned", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		logic, _, mockRequester := newPollLogic(t, ctrl)
		eventTime := time.Date(2026, time.November, 1, 18, 0, 0, 0, time.UTC)
		event := finalBackfillEvent(eventTime, "g1", "BAL", "BUF", 10, 36, nil, nil)
		info := gameEvent{id: "g1", awayAbv: "BUF", homeAbv: "BAL", awayScore: 36, homeScore: 10}
		sentinel := errors.New("summary down")
		mockRequester.EXPECT().GetGameSummary(gomock.Any(), "g1").Return(rest.SummaryResponse{}, sentinel)

		_, err := logic.backfillQuarterRows(context.Background(), event, info)
		require.ErrorIs(t, err, sentinel)
	})
}

func TestIsFinalBackfillEvent(t *testing.T) {
	eventTime := time.Date(2026, time.November, 1, 18, 0, 0, 0, time.UTC)
	testCases := []struct {
		name      string
		nameValue string
		completed bool
		want      bool
	}{
		{name: "completed flag", nameValue: "STATUS_IN_PROGRESS", completed: true, want: true},
		{name: "STATUS_FINAL", nameValue: "STATUS_FINAL", want: true},
		{name: "status_final case insensitive", nameValue: " status_final ", want: true},
		{name: "live", nameValue: "STATUS_IN_PROGRESS", want: false},
		{name: "scheduled", nameValue: "STATUS_SCHEDULED", want: false},
		{name: "postponed", nameValue: "STATUS_POSTPONED", want: false},
		{name: "canceled", nameValue: "STATUS_CANCELED", want: false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "BAL", "BUF", "0", "0")
			setEventStatus(&event, tc.nameValue, "in", "whatever", "", "0:00", 4, tc.completed)
			assert.Equal(t, tc.want, isFinalBackfillEvent(event))
		})
	}
}

func TestBackfillDates(t *testing.T) {
	t.Run("inclusive single day", func(t *testing.T) {
		day := time.Date(2026, time.November, 15, 12, 30, 0, 0, time.UTC)
		dates, err := backfillDates(day, day)
		require.NoError(t, err)
		require.Len(t, dates, 1)
		assert.Equal(t, "2026-11-15", dates[0].Format(backfillDisplayDateLayout))
		assert.Equal(t, backfillLocation, dates[0].Location())
		assert.Equal(t, 0, dates[0].Hour())
	})

	t.Run("cross month and year", func(t *testing.T) {
		from := time.Date(2026, time.December, 30, 23, 59, 0, 0, time.UTC)
		to := time.Date(2027, time.January, 2, 1, 0, 0, 0, time.UTC)
		dates, err := backfillDates(from, to)
		require.NoError(t, err)
		got := make([]string, 0, len(dates))
		for _, date := range dates {
			got = append(got, date.Format(backfillDisplayDateLayout))
			assert.Equal(t, 0, date.Hour())
			assert.Equal(t, backfillLocation, date.Location())
		}
		assert.Equal(t, []string{"2026-12-30", "2026-12-31", "2027-01-01", "2027-01-02"}, got)
	})

	t.Run("DST transition days remain eastern midnights", func(t *testing.T) {
		from := time.Date(2026, time.March, 7, 0, 0, 0, 0, time.UTC)
		to := time.Date(2026, time.March, 9, 0, 0, 0, 0, time.UTC)
		dates, err := backfillDates(from, to)
		require.NoError(t, err)
		require.Len(t, dates, 3)
		assert.Equal(t, []string{"2026-03-07", "2026-03-08", "2026-03-09"}, []string{
			dates[0].Format(backfillDisplayDateLayout),
			dates[1].Format(backfillDisplayDateLayout),
			dates[2].Format(backfillDisplayDateLayout),
		})
	})

	t.Run("from after to is an error", func(t *testing.T) {
		_, err := backfillDates(
			time.Date(2026, time.November, 16, 0, 0, 0, 0, time.UTC),
			time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC),
		)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "after")
	})
}

func TestLogic_BackfillDateFetchFailureProcessesOtherDates(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
	logic.backfillAttempts = 2
	logic.backfillRetryDelay = -1

	eventTime := time.Date(2026, time.November, 16, 18, 0, 0, 0, time.UTC)
	event := finalBackfillEvent(eventTime, "401873026", "BAL", "BUF", 10, 36, linescores(7, 0, 3, 0), linescores(10, 6, 7, 13))
	existing := repository.Game{ID: event.ID, GameTime: eventTime, Quarter: "F", GameClock: "Final"}

	mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), "20261115").Return(rest.ScoreboardResponse{}, errors.New("boom")).Times(2)
	mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), "20261116").Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)
	mockRepo.EXPECT().UpsertQuarterScores(gomock.Any()).DoAndReturn(func(rows []repository.GameQuarterScore) error {
		assert.Equal(t, expectedBUFBALRows(event.ID), rows)
		return nil
	})

	summary, err := logic.Backfill(context.Background(),
		time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC),
		time.Date(2026, time.November, 16, 0, 0, 0, 0, time.UTC),
		2)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "2026-11-15")
	assert.Contains(t, err.Error(), "boom")
	assert.Equal(t, 2, summary.DatesScanned)
	require.Len(t, summary.Errors, 1)
	assert.Equal(t, 1, summary.EventsSeen)
	assert.Equal(t, 1, summary.FinalGames)
	assert.Equal(t, 1, summary.GamesUnchanged)
	assert.Equal(t, 8, summary.QuarterRowsPrepared)
}

func TestLogic_BackfillRetriesTransientDateFetch(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
	logic.backfillAttempts = 3
	logic.backfillRetryDelay = -1

	eventTime := time.Date(2026, time.November, 15, 18, 0, 0, 0, time.UTC)
	event := finalBackfillEvent(eventTime, "401873026", "BAL", "BUF", 10, 36, linescores(7, 0, 3, 0), linescores(10, 6, 7, 13))
	existing := repository.Game{ID: event.ID, GameTime: eventTime, Quarter: "F", GameClock: "Final"}

	gomock.InOrder(
		mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), "20261115").Return(rest.ScoreboardResponse{}, errors.New("transient")),
		mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), "20261115").Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil),
	)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)
	mockRepo.EXPECT().UpsertQuarterScores(gomock.Any()).Return(nil)

	day := time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC)
	summary, err := logic.Backfill(context.Background(), day, day, 1)
	require.NoError(t, err)
	assert.Empty(t, summary.Errors)
	assert.Equal(t, 1, summary.GamesUnchanged)
}

func TestLogic_BackfillUpdatesExistingEmptyGame(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
	logic.backfillRetryDelay = -1

	eventTime := time.Date(2026, time.November, 15, 18, 0, 0, 0, time.UTC)
	event := finalBackfillEvent(eventTime, "401873026", "BAL", "BUF", 10, 36, linescores(7, 0, 3, 0), linescores(10, 6, 7, 13))
	existing := repository.Game{
		ID:        event.ID,
		GameTime:  time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC),
		Quarter:   "",
		GameClock: "",
	}

	mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), "20261115").Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).DoAndReturn(func(start time.Time, end *time.Time) ([]repository.Game, error) {
		assert.Equal(t, time.Date(2026, time.November, 15, 5, 0, 0, 0, time.UTC), start)
		require.NotNil(t, end)
		assert.Equal(t, time.Date(2026, time.November, 16, 5, 0, 0, 0, time.UTC), *end)
		return []repository.Game{existing}, nil
	})
	mockRepo.EXPECT().UpdateGamesBatch(gomock.Any()).DoAndReturn(func(games []repository.Game) error {
		assert.Equal(t, []repository.Game{{
			ID:        event.ID,
			GameTime:  eventTime,
			Quarter:   "F",
			GameClock: "Final",
		}}, games)
		return nil
	})
	mockRepo.EXPECT().UpsertQuarterScores(gomock.Any()).DoAndReturn(func(rows []repository.GameQuarterScore) error {
		assert.Equal(t, expectedBUFBALRows(event.ID), rows)
		return nil
	})

	day := time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC)
	summary, err := logic.Backfill(context.Background(), day, day, 1)
	require.NoError(t, err)
	assert.Equal(t, BackfillSummary{
		DatesScanned:        1,
		EventsSeen:          1,
		FinalGames:          1,
		GamesUpdated:        1,
		QuarterRowsPrepared: 8,
	}, summary)
}

func TestLogic_BackfillSkipsIdenticalFinalGameUpdate(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
	logic.backfillRetryDelay = -1

	eventTime := time.Date(2026, time.November, 15, 18, 0, 0, 0, time.UTC)
	event := finalBackfillEvent(eventTime, "401873026", "BAL", "BUF", 10, 36, linescores(7, 0, 3, 0), linescores(10, 6, 7, 13))
	existing := repository.Game{ID: event.ID, GameTime: eventTime, Quarter: "F", GameClock: "Final"}

	mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), "20261115").Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)
	mockRepo.EXPECT().UpsertQuarterScores(gomock.Any()).DoAndReturn(func(rows []repository.GameQuarterScore) error {
		assert.Equal(t, expectedBUFBALRows(event.ID), rows)
		return nil
	})

	day := time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC)
	summary, err := logic.Backfill(context.Background(), day, day, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, summary.GamesUnchanged)
	assert.Equal(t, 0, summary.GamesUpdated)
	assert.Equal(t, 0, summary.GamesInserted)
	assert.Equal(t, 8, summary.QuarterRowsPrepared)
}

func TestLogic_BackfillInsertsMissingGame(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
	logic.backfillRetryDelay = -1

	eventTime := time.Date(2026, time.November, 15, 18, 0, 0, 0, time.UTC)
	event := finalBackfillEvent(eventTime, "401873026", "BAL", "BUF", 10, 36, linescores(7, 0, 3, 0), linescores(10, 6, 7, 13))
	awayTeam := &repository.Team{ID: uuid.New(), Abbreviation: "BUF"}
	homeTeam := &repository.Team{ID: uuid.New(), Abbreviation: "BAL"}

	mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), "20261115").Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return(nil, repository.ErrNoGames)
	mockRepo.EXPECT().GetGame(event.ID).Return(repository.Game{}, repository.ErrNoGame)
	mockRepo.EXPECT().GetTeamByAbv("BUF").Return(awayTeam, nil)
	mockRepo.EXPECT().GetTeamByAbv("BAL").Return(homeTeam, nil)
	mockRepo.EXPECT().InsertGameWithQuarterScores(gomock.Any(), gomock.Any()).DoAndReturn(func(game repository.Game, rows []repository.GameQuarterScore) error {
		assert.Equal(t, repository.Game{
			ID:        event.ID,
			GameTime:  eventTime,
			Quarter:   "F",
			GameClock: "Final",
			AwayTeam:  awayTeam.ID.String(),
			HomeTeam:  homeTeam.ID.String(),
		}, game)
		require.Len(t, rows, 8)
		for _, row := range rows {
			assert.Equal(t, event.ID, row.GameID)
			assert.Equal(t, 0, row.Score)
		}
		assert.Equal(t, []string{"1", "2", "3", "4", "1", "2", "3", "4"}, []string{
			rows[0].Quarter, rows[1].Quarter, rows[2].Quarter, rows[3].Quarter,
			rows[4].Quarter, rows[5].Quarter, rows[6].Quarter, rows[7].Quarter,
		})
		assert.Equal(t, []string{"BUF", "BUF", "BUF", "BUF", "BAL", "BAL", "BAL", "BAL"}, []string{
			rows[0].TeamID, rows[1].TeamID, rows[2].TeamID, rows[3].TeamID,
			rows[4].TeamID, rows[5].TeamID, rows[6].TeamID, rows[7].TeamID,
		})
		return nil
	})
	mockRepo.EXPECT().UpsertQuarterScores(gomock.Any()).DoAndReturn(func(rows []repository.GameQuarterScore) error {
		assert.Equal(t, expectedBUFBALRows(event.ID), rows)
		return nil
	})

	day := time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC)
	summary, err := logic.Backfill(context.Background(), day, day, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, summary.GamesInserted)
	assert.Equal(t, 0, summary.GamesUpdated)
	assert.Equal(t, 0, summary.GamesUnchanged)
	assert.Equal(t, 8, summary.QuarterRowsPrepared)
}

func TestLogic_BackfillSkipsUnknownTeamFinalEvent(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
	logic.backfillRetryDelay = -1

	// The Pro Bowl (AFC vs NFC) is a completed ESPN event with no franchise
	// rows in the team table; it should be skipped without failing the run.
	eventTime := time.Date(2026, time.February, 3, 18, 0, 0, 0, time.UTC)
	event := finalBackfillEvent(eventTime, "401831718", "NFC", "AFC", 66, 52, linescores(14, 22, 16, 14), linescores(16, 28, 8, 0))

	mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), "20260203").Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return(nil, repository.ErrNoGames)
	mockRepo.EXPECT().GetGame(event.ID).Return(repository.Game{}, repository.ErrNoGame)
	mockRepo.EXPECT().GetTeamByAbv("AFC").Return(nil, repository.ErrNoTeam)

	day := time.Date(2026, time.February, 3, 0, 0, 0, 0, time.UTC)
	summary, err := logic.Backfill(context.Background(), day, day, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, summary.FinalGames)
	assert.Equal(t, 1, summary.UnknownTeamSkipped)
	assert.Equal(t, 0, summary.GamesInserted)
	assert.Equal(t, 0, summary.QuarterRowsPrepared)
	assert.Empty(t, summary.Errors)
}

func TestLogic_BackfillDryRunPerformsNoWrites(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
	logic.backfillRetryDelay = -1
	logic.DryRun = true

	eventTime := time.Date(2026, time.November, 15, 18, 0, 0, 0, time.UTC)
	event := finalBackfillEvent(eventTime, "401873026", "BAL", "BUF", 10, 36, linescores(7, 0, 3, 0), linescores(10, 6, 7, 13))
	existing := repository.Game{ID: event.ID, GameTime: eventTime, Quarter: "", GameClock: ""}

	mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), "20261115").Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)

	day := time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC)
	summary, err := logic.Backfill(context.Background(), day, day, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, summary.GamesUpdated)
	assert.Equal(t, 0, summary.GamesInserted)
	assert.Equal(t, 8, summary.QuarterRowsPrepared)
	assert.Empty(t, summary.Errors)
}

func TestLogic_BackfillNonFinalEventPerformsNoWrites(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
	logic.backfillRetryDelay = -1

	eventTime := time.Date(2026, time.November, 15, 18, 0, 0, 0, time.UTC)
	event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "BAL", "BUF", "7", "7")
	setEventStatus(&event, "STATUS_IN_PROGRESS", "in", "In Progress", "2nd", "08:30", 2, false)

	mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), "20261115").Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{{ID: "g1", GameTime: eventTime, Quarter: "2", GameClock: "08:30"}}, nil)

	day := time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC)
	summary, err := logic.Backfill(context.Background(), day, day, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, summary.EventsSeen)
	assert.Equal(t, 1, summary.NonFinalSkipped)
	assert.Equal(t, 0, summary.FinalGames)
	assert.Equal(t, 0, summary.QuarterRowsPrepared)
}

func TestLogic_BackfillMismatchedLinescoresSkipGameWithoutWrites(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
	logic.backfillRetryDelay = -1

	eventTime := time.Date(2026, time.November, 15, 18, 0, 0, 0, time.UTC)
	event := finalBackfillEvent(eventTime, "401873026", "BAL", "BUF", 10, 36, linescores(7, 0, 0, 0), linescores(10, 6, 7, 0))
	existing := repository.Game{ID: event.ID, GameTime: time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC)}
	summaryResp := testSummaryResponse(t, `{"header":{"competitions":[{"competitors":[
		{"homeAway":"home","score":"10","team":{"abbreviation":"BAL"},"linescores":[{"displayValue":"7"},{"displayValue":"0"},{"displayValue":"0"},{"displayValue":"0"}]},
		{"homeAway":"away","score":"36","team":{"abbreviation":"BUF"},"linescores":[{"displayValue":"10"},{"displayValue":"6"},{"displayValue":"7"},{"displayValue":"0"}]}
	]}]}}`)

	mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), "20261115").Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)
	mockRequester.EXPECT().GetGameSummary(gomock.Any(), event.ID).Return(summaryResp, nil)

	day := time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC)
	summary, err := logic.Backfill(context.Background(), day, day, 1)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no usable linescores")
	assert.Len(t, summary.Errors, 1)
	assert.Equal(t, 1, summary.FinalGames)
	assert.Equal(t, 0, summary.GamesUpdated)
	assert.Equal(t, 0, summary.QuarterRowsPrepared)
}

func TestLogic_BackfillDeduplicatesEventsAcrossDates(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
	logic.backfillRetryDelay = -1

	eventTime := time.Date(2026, time.November, 15, 18, 0, 0, 0, time.UTC)
	event := finalBackfillEvent(eventTime, "401873026", "BAL", "BUF", 10, 36, linescores(7, 0, 3, 0), linescores(10, 6, 7, 13))
	existing := repository.Game{ID: event.ID, GameTime: eventTime, Quarter: "F", GameClock: "Final"}
	resp := rest.ScoreboardResponse{Events: []rest.Event{event}}

	mockRequester.EXPECT().GetScoreboardForDateContext(gomock.Any(), gomock.Any()).Return(resp, nil).Times(2)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)
	mockRepo.EXPECT().UpsertQuarterScores(gomock.Any()).DoAndReturn(func(rows []repository.GameQuarterScore) error {
		assert.Equal(t, expectedBUFBALRows(event.ID), rows)
		return nil
	})

	summary, err := logic.Backfill(context.Background(),
		time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC),
		time.Date(2026, time.November, 16, 0, 0, 0, 0, time.UTC),
		2)
	require.NoError(t, err)
	assert.Equal(t, 2, summary.DatesScanned)
	assert.Equal(t, 1, summary.EventsSeen)
	assert.Equal(t, 1, summary.FinalGames)
	assert.Equal(t, 1, summary.GamesUnchanged)
	assert.Equal(t, 8, summary.QuarterRowsPrepared)
}
