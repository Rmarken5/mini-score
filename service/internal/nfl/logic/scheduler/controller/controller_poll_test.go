package controller

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/rest"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/scraper"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/general"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

var pollTestNow = time.Date(2026, time.October, 4, 18, 0, 0, 0, time.UTC)

func scheduleEvent(id, date, homeAbv, awayAbv, homeScore, awayScore string) rest.Event {
	var event rest.Event
	event.ID = id
	event.UID = "s:20~l:28~e:" + id
	event.Date = date
	event.Competitions = []rest.Competition{{
		Competitors: []rest.Competitor{
			{HomeAway: "home", Score: homeScore, Team: struct {
				Abbreviation     string `json:"abbreviation"`
				DisplayName      string `json:"displayName"`
				ShortDisplayName string `json:"shortDisplayName"`
			}{Abbreviation: homeAbv}},
			{HomeAway: "away", Score: awayScore, Team: struct {
				Abbreviation     string `json:"abbreviation"`
				DisplayName      string `json:"displayName"`
				ShortDisplayName string `json:"shortDisplayName"`
			}{Abbreviation: awayAbv}},
		},
	}}
	return event
}

func setEventStatus(event *rest.Event, name, state, description, detail, displayClock string, period int, completed bool) {
	event.Status.Period = period
	event.Status.DisplayClock = displayClock
	event.Status.Type.Name = name
	event.Status.Type.State = state
	event.Status.Type.Description = description
	event.Status.Type.Detail = detail
	event.Status.Type.ShortDetail = detail
	event.Status.Type.Completed = completed
}

func testSummaryResponse(t *testing.T, raw string) rest.SummaryResponse {
	t.Helper()
	var summary rest.SummaryResponse
	require.NoError(t, json.Unmarshal([]byte(raw), &summary))
	return summary
}

func quarterRows(gameID string, scores map[string][4]int) []repository.GameTeamQuarterScore {
	rows := make([]repository.GameTeamQuarterScore, 0, len(scores)*4)
	for team, values := range scores {
		for i, value := range values {
			rows = append(rows, repository.GameTeamQuarterScore{
				GameID:           gameID,
				TeamAbbreviation: team,
				Quarter:          string(rune('1' + i)),
				Score:            itoa(value),
			})
		}
	}
	return rows
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		digits = append([]byte{'-'}, digits...)
	}
	return string(digits)
}

func newPollLogic(t *testing.T, ctrl *gomock.Controller) (*Logic, *repository.MockRepository, *rest.MockRequester) {
	t.Helper()
	mockRepo := repository.NewMockRepository(ctrl)
	mockRequester := rest.NewMockRequester(ctrl)
	logic := &Logic{
		logger:       zerolog.Nop(),
		repo:         mockRepo,
		requester:    mockRequester,
		clockCache:   make(map[string]string),
		summaryCache: make(map[string]string),
		now:          func() time.Time { return pollTestNow },
	}
	return logic, mockRepo, mockRequester
}

func TestLogic_PollUpdatesLiveClockAndQuarterOnlyWhenChanged(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
	event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "KC", "BAL", "7", "7")
	setEventStatus(&event, "STATUS_IN_PROGRESS", "in", "In Progress", "2nd", "08:30", 2, false)

	existing := repository.Game{
		ID:        "g1",
		GameTime:  eventTime,
		Quarter:   "1",
		GameClock: "15:00",
		AwayTeam:  uuid.NewString(),
		HomeTeam:  uuid.NewString(),
	}

	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(
		quarterRows("g1", map[string][4]int{"BAL": {7, 0, 0, 0}, "KC": {7, 0, 0, 0}}), nil)
	mockRepo.EXPECT().UpdateGamesBatch(gomock.Any()).DoAndReturn(func(games []repository.Game) error {
		require.Len(t, games, 1)
		assert.Equal(t, repository.Game{ID: "g1", GameTime: eventTime, Quarter: "2", GameClock: "08:30"}, games[0])
		return nil
	}).Times(1)

	require.NoError(t, logic.Poll(context.Background()))
}

func TestLogic_PollNoWritesWhenNothingChanged(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
	event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "KC", "BAL", "7", "7")
	setEventStatus(&event, "STATUS_IN_PROGRESS", "in", "In Progress", "2nd", "08:30", 2, false)

	existing := repository.Game{
		ID: "g1", GameTime: eventTime, Quarter: "2", GameClock: "08:30",
	}
	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(
		quarterRows("g1", map[string][4]int{"BAL": {7, 0, 0, 0}, "KC": {7, 0, 0, 0}}), nil)

	require.NoError(t, logic.Poll(context.Background()))
}

func TestLogic_PollTransitionsToFinalAndFetchesSummary(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
	event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "KC", "BAL", "21", "14")
	setEventStatus(&event, "STATUS_FINAL", "post", "Final", "Final", "0:00", 4, true)

	existing := repository.Game{ID: "g1", GameTime: eventTime, Quarter: "4", GameClock: "0:12"}
	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(
		quarterRows("g1", map[string][4]int{"BAL": {0, 0, 0, 0}, "KC": {0, 0, 0, 0}}), nil)
	mockRepo.EXPECT().UpdateGamesBatch(gomock.Any()).DoAndReturn(func(games []repository.Game) error {
		require.Len(t, games, 1)
		assert.Equal(t, "F", games[0].Quarter)
		assert.Equal(t, "Final", games[0].GameClock)
		return nil
	})

	summary := testSummaryResponse(t, `{"header":{"competitions":[{"competitors":[
		{"homeAway":"home","score":"21","team":{"abbreviation":"KC"},"linescores":[{"displayValue":"7"},{"displayValue":"7"},{"displayValue":"7"},{"displayValue":"0"}]},
		{"homeAway":"away","score":"14","team":{"abbreviation":"BAL"},"linescores":[{"displayValue":"7"},{"displayValue":"7"},{"displayValue":"0"},{"displayValue":"0"}]}
	]}]}}`)

	mockRequester.EXPECT().GetGameSummary(gomock.Any(), "g1").Return(summary, nil)
	mockRepo.EXPECT().UpsertQuarterScores(gomock.Any()).DoAndReturn(func(scores []repository.GameQuarterScore) error {
		assert.ElementsMatch(t, []repository.GameQuarterScore{
			{GameID: "g1", TeamID: "KC", Quarter: "1", Score: 7},
			{GameID: "g1", TeamID: "KC", Quarter: "2", Score: 7},
			{GameID: "g1", TeamID: "KC", Quarter: "3", Score: 7},
			{GameID: "g1", TeamID: "BAL", Quarter: "1", Score: 7},
			{GameID: "g1", TeamID: "BAL", Quarter: "2", Score: 7},
		}, scores)
		return nil
	})

	require.NoError(t, logic.Poll(context.Background()))
}

func TestLogic_PollScoreChangeTriggersSummaryFetch(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
	event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "KC", "BAL", "14", "7")
	setEventStatus(&event, "STATUS_IN_PROGRESS", "in", "In Progress", "3rd", "04:00", 3, false)

	scoreboardResp := rest.ScoreboardResponse{Events: []rest.Event{event}}

	summary := testSummaryResponse(t, `{"header":{"competitions":[{"competitors":[
		{"homeAway":"home","score":"14","team":{"abbreviation":"KC"},"linescores":[{"displayValue":"7"},{"displayValue":"0"},{"displayValue":"7"},{"displayValue":"0"}]},
		{"homeAway":"away","score":"7","team":{"abbreviation":"BAL"},"linescores":[{"displayValue":"7"},{"displayValue":"0"},{"displayValue":"0"},{"displayValue":"0"}]}
	]}]}}`)

	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(scoreboardResp, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{{ID: "g1", GameTime: eventTime, Quarter: "2", GameClock: "12:00"}}, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(
		quarterRows("g1", map[string][4]int{"BAL": {7, 0, 0, 0}, "KC": {7, 0, 0, 0}}), nil)
	mockRepo.EXPECT().UpdateGamesBatch(gomock.Any()).DoAndReturn(func(games []repository.Game) error {
		require.Len(t, games, 1)
		assert.Equal(t, "3", games[0].Quarter)
		assert.Equal(t, "04:00", games[0].GameClock)
		return nil
	})
	mockRequester.EXPECT().GetGameSummary(gomock.Any(), "g1").Return(summary, nil)
	mockRepo.EXPECT().UpsertQuarterScores(gomock.Any()).DoAndReturn(func(scores []repository.GameQuarterScore) error {
		assert.ElementsMatch(t, []repository.GameQuarterScore{
			{GameID: "g1", TeamID: "KC", Quarter: "3", Score: 7},
		}, scores)
		return nil
	})
	require.NoError(t, logic.Poll(context.Background()))

	// Second poll with the same totals but stale stored rows: cache marker suppresses refetch.
	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(scoreboardResp, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{{ID: "g1", GameTime: eventTime, Quarter: "3", GameClock: "04:00"}}, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(
		quarterRows("g1", map[string][4]int{"BAL": {7, 0, 0, 0}, "KC": {7, 0, 0, 0}}), nil)
	require.NoError(t, logic.Poll(context.Background()))
}

func TestLogic_PollHandlesPostponedWithoutSummaryAndStopsWriting(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
	event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "KC", "BAL", "0", "0")
	setEventStatus(&event, "STATUS_POSTPONED", "post", "Postponed", "Postponed", "", 0, false)

	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{{ID: "g1", GameTime: eventTime}}, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, repository.ErrNoGames)
	mockRepo.EXPECT().UpdateGamesBatch(gomock.Any()).DoAndReturn(func(games []repository.Game) error {
		require.Len(t, games, 1)
		assert.Equal(t, "", games[0].Quarter)
		assert.Equal(t, "Postponed", games[0].GameClock)
		return nil
	})

	require.NoError(t, logic.Poll(context.Background()))

	// Already marked postponed: no further writes or summary fetches.
	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{{ID: "g1", GameTime: eventTime, Quarter: "", GameClock: "Postponed"}}, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, repository.ErrNoGames)
	require.NoError(t, logic.Poll(context.Background()))
}

func TestLogic_PollDoesNotOverwriteFinalWithPregame(t *testing.T) {
	eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
	event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "KC", "BAL", "0", "0")
	setEventStatus(&event, "STATUS_SCHEDULED", "pre", "Scheduled", "Sun 1:00 PM", "0:00", 0, false)
	existing := repository.Game{ID: "g1", GameTime: eventTime, Quarter: "F", GameClock: "Final"}

	state := desiredState(event, existing, true)
	assert.Equal(t, gameStateFinal, state.kind)
	assert.Equal(t, "F", state.quarter)
	assert.Equal(t, "Final", state.clock)
}

func TestDesiredState(t *testing.T) {
	base := repository.Game{Quarter: "", GameClock: ""}
	testCases := map[string]struct {
		mutate   func(*rest.Event)
		existing repository.Game
		existed  bool
		wantKind gameStateKind
		wantQ    string
		wantC    string
	}{
		"final": {
			mutate: func(e *rest.Event) {
				setEventStatus(e, "STATUS_FINAL", "post", "Final", "Final", "0:00", 4, true)
			},
			existed: true, existing: repository.Game{Quarter: "4"}, wantKind: gameStateFinal, wantQ: "F", wantC: "Final",
		},
		"live": {
			mutate: func(e *rest.Event) {
				setEventStatus(e, "STATUS_IN_PROGRESS", "in", "In Progress", "3rd", "05:12", 3, false)
			},
			existed: true, existing: repository.Game{Quarter: "2"}, wantKind: gameStateLive, wantQ: "3", wantC: "05:12",
		},
		"scheduled": {
			mutate: func(e *rest.Event) {
				setEventStatus(e, "STATUS_SCHEDULED", "pre", "Scheduled", "Sun 1:00 PM", "0:00", 0, false)
			},
			existed: true, existing: repository.Game{Quarter: "1", GameClock: "10:00"}, wantKind: gameStateScheduled, wantQ: "", wantC: "",
		},
		"postponed": {
			mutate: func(e *rest.Event) {
				setEventStatus(e, "STATUS_POSTPONED", "post", "Postponed", "Postponed", "", 0, false)
			},
			existed: true, existing: base, wantKind: gameStateTerminal, wantQ: "", wantC: "Postponed",
		},
		"canceled by description": {
			mutate: func(e *rest.Event) {
				setEventStatus(e, "STATUS_CANCELED", "post", "Canceled", "Canceled", "", 0, false)
			},
			existed: true, existing: base, wantKind: gameStateTerminal, wantQ: "", wantC: "Canceled",
		},
		"unknown status": {
			mutate: func(e *rest.Event) {
				setEventStatus(e, "STATUS_SOMETHING_NEW", "weird", "Weird", "Weird", "", 0, false)
			},
			existed: true, existing: base, wantKind: gameStateUnknown,
		},
		"final not overwritten by scheduled": {
			mutate: func(e *rest.Event) {
				setEventStatus(e, "STATUS_SCHEDULED", "pre", "Scheduled", "Sun 1:00 PM", "0:00", 0, false)
			},
			existed: true, existing: repository.Game{Quarter: "F", GameClock: "Final"}, wantKind: gameStateFinal, wantQ: "F", wantC: "Final",
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			event := scheduleEvent("g1", time.Now().Format(time.RFC3339), "KC", "BAL", "0", "0")
			tc.mutate(&event)
			got := desiredState(event, tc.existing, tc.existed)
			assert.Equal(t, tc.wantKind, got.kind)
			assert.Equal(t, tc.wantQ, got.quarter)
			assert.Equal(t, tc.wantC, got.clock)
		})
	}
}

func TestLogic_PollInsertsMissingGameFromScoreboard(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
	event := scheduleEvent("new-1", eventTime.Format(time.RFC3339), "KC", "BAL", "0", "0")
	setEventStatus(&event, "STATUS_SCHEDULED", "pre", "Scheduled", "Sun 1:00 PM", "0:00", 0, false)
	awayTeam := &repository.Team{ID: uuid.New(), Abbreviation: "BAL"}
	homeTeam := &repository.Team{ID: uuid.New(), Abbreviation: "KC"}

	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return(nil, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)
	mockRepo.EXPECT().GetTeamByAbv("BAL").Return(awayTeam, nil)
	mockRepo.EXPECT().GetTeamByAbv("KC").Return(homeTeam, nil)
	mockRepo.EXPECT().InsertGameWithQuarterScores(gomock.Any(), gomock.Any()).DoAndReturn(func(game repository.Game, rows []repository.GameQuarterScore) error {
		assert.Equal(t, "new-1", game.ID)
		assert.Equal(t, eventTime, game.GameTime)
		assert.Equal(t, "", game.Quarter)
		assert.Equal(t, "", game.GameClock)
		assert.Equal(t, awayTeam.ID.String(), game.AwayTeam)
		assert.Equal(t, homeTeam.ID.String(), game.HomeTeam)
		assert.Len(t, rows, 8)
		return nil
	})

	require.NoError(t, logic.Poll(context.Background()))
}

func TestLogic_PollSkipsUnknownTeamOnInsert(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
	event := scheduleEvent("new-1", eventTime.Format(time.RFC3339), "KC", "XXX", "0", "0")
	setEventStatus(&event, "STATUS_SCHEDULED", "pre", "Scheduled", "Sun 1:00 PM", "0:00", 0, false)

	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return(nil, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)
	mockRepo.EXPECT().GetTeamByAbv("XXX").Return(nil, repository.ErrNoTeam)

	err := logic.Poll(context.Background())
	assert.ErrorIs(t, err, repository.ErrNoTeam)
}

func TestSelectRelevantWeeks(t *testing.T) {
	base := time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)
	weeks := scraper.BySeasonType{
		{WeekNumber: 1, Year: 2026, SeasonType: scraper.RegSeason, StartDate: scraper.CustomTime{Time: base}, EndDate: scraper.CustomTime{Time: base.Add(7 * 24 * time.Hour)}},
		{WeekNumber: 2, Year: 2026, SeasonType: scraper.RegSeason, StartDate: scraper.CustomTime{Time: base.Add(7 * 24 * time.Hour)}, EndDate: scraper.CustomTime{Time: base.Add(14 * 24 * time.Hour)}},
		{WeekNumber: 3, Year: 2026, SeasonType: scraper.RegSeason, StartDate: scraper.CustomTime{Time: base.Add(14 * 24 * time.Hour)}, EndDate: scraper.CustomTime{Time: base.Add(21 * 24 * time.Hour)}},
		{WeekNumber: 4, Year: 2026, SeasonType: scraper.RegSeason, StartDate: scraper.CustomTime{Time: base.Add(21 * 24 * time.Hour)}, EndDate: scraper.CustomTime{Time: base.Add(28 * 24 * time.Hour)}},
	}

	now := base.Add(8 * 24 * time.Hour)
	got := selectRelevantWeeks(weeks, now)
	require.Len(t, got, 2)
	assert.Equal(t, 2, got[0].WeekNumber)
	assert.Equal(t, 3, got[1].WeekNumber)

	// Before the season starts, fetch the first week and the following week.
	got = selectRelevantWeeks(weeks, base.Add(-48*time.Hour))
	require.Len(t, got, 2)
	assert.Equal(t, 1, got[0].WeekNumber)
	assert.Equal(t, 2, got[1].WeekNumber)

	// After the season, fetch only the last week.
	got = selectRelevantWeeks(weeks, base.Add(40*24*time.Hour))
	require.Len(t, got, 1)
	assert.Equal(t, 4, got[0].WeekNumber)

	assert.Nil(t, selectRelevantWeeks(nil, now))
}

func TestLogic_SyncScheduleContextFetchesOnlyRelevantWeeks(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockScraper := scraper.NewMockScheduleScraper(ctrl)
	mockRepo := repository.NewMockRepository(ctrl)
	logic := &Logic{
		logger:   zerolog.Nop(),
		scrapper: mockScraper,
		repo:     mockRepo,
		now:      func() time.Time { return pollTestNow },
	}

	base := time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)
	weeks := scraper.BySeasonType{
		{WeekNumber: 1, Year: 2026, SeasonType: scraper.RegSeason, StartDate: scraper.CustomTime{Time: base}, EndDate: scraper.CustomTime{Time: base.AddDate(0, 0, 7)}},
		{WeekNumber: 5, Year: 2026, SeasonType: scraper.RegSeason, StartDate: scraper.CustomTime{Time: base.AddDate(0, 0, 28)}, EndDate: scraper.CustomTime{Time: base.AddDate(0, 0, 35)}},
		{WeekNumber: 6, Year: 2026, SeasonType: scraper.RegSeason, StartDate: scraper.CustomTime{Time: base.AddDate(0, 0, 35)}, EndDate: scraper.CustomTime{Time: base.AddDate(0, 0, 42)}},
	}
	// pollTestNow (2026-10-04) falls in week 5.
	mockScraper.EXPECT().FetchScheduleContext(gomock.Any()).Return(weeks, nil)
	mockScraper.EXPECT().FetchGamesForWeeksContext(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, got []scraper.Week) (scraper.Games, error) {
		require.Len(t, got, 2)
		assert.Equal(t, 5, got[0].WeekNumber)
		assert.Equal(t, 6, got[1].WeekNumber)
		return scraper.Games{}, nil
	})

	require.NoError(t, logic.syncScheduleContext(context.Background()))
}

func TestLogic_SyncScheduleContextReturnsScraperError(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockScraper := scraper.NewMockScheduleScraper(ctrl)
	mockScraper.EXPECT().FetchScheduleContext(gomock.Any()).Return(nil, errors.New("boom"))
	logic := &Logic{logger: zerolog.Nop(), scrapper: mockScraper}
	assert.ErrorContains(t, logic.syncScheduleContext(context.Background()), "boom")
}

func TestLogic_PollReturnsScoreboardError(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, _, mockRequester := newPollLogic(t, ctrl)
	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{}, errors.New("offline"))
	err := logic.Poll(context.Background())
	assert.ErrorContains(t, err, "offline")
}

func TestLogic_PollUsesEasternWeekWindow(t *testing.T) {
	// Sanity check that poll week window matches general StartTime/EndTime.
	start := general.StartTime(pollTestNow)
	end := general.EndTime(pollTestNow)
	assert.True(t, pollTestNow.After(start))
	assert.True(t, pollTestNow.Before(end))
}

func TestLogic_PollReturnsErrorWhenGetGamesFails(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	event := scheduleEvent("g1", time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC).Format(time.RFC3339), "KC", "BAL", "0", "0")
	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return(nil, errors.New("db down"))

	err := logic.Poll(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "get games")
	assert.Contains(t, err.Error(), "db down")
}

func TestLogic_PollReturnsErrNoGamesAsEmpty(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
	event := scheduleEvent("g-new", eventTime.Format(time.RFC3339), "KC", "BAL", "0", "0")
	setEventStatus(&event, "STATUS_SCHEDULED", "pre", "Scheduled", "12:00 PM", "0:00", 0, false)

	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return(nil, repository.ErrNoGames)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, repository.ErrNoGames)
	mockRepo.EXPECT().GetTeamByAbv("BAL").Return(&repository.Team{ID: uuid.New(), Abbreviation: "BAL"}, nil)
	mockRepo.EXPECT().GetTeamByAbv("KC").Return(&repository.Team{ID: uuid.New(), Abbreviation: "KC"}, nil)
	mockRepo.EXPECT().InsertGameWithQuarterScores(gomock.Any(), gomock.Any()).Return(nil)

	require.NoError(t, logic.Poll(context.Background()))
}

func TestLogic_PollReturnsErrorWhenQuarterScoresFail(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
	event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "KC", "BAL", "0", "0")
	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{{ID: "g1", GameTime: eventTime}}, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, errors.New("quarter db down"))

	err := logic.Poll(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "get quarter scores")
	assert.Contains(t, err.Error(), "quarter db down")
}

func TestLogic_PollJoinsBatchUpdateError(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
	event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "KC", "BAL", "0", "0")
	setEventStatus(&event, "STATUS_SCHEDULED", "pre", "Scheduled", "12:00 PM", "0:00", 0, false)
	existing := repository.Game{ID: "g1", GameTime: eventTime, Quarter: "1", GameClock: "10:00"}

	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)
	mockRepo.EXPECT().UpdateGamesBatch(gomock.Any()).Return(repository.ErrUpdateGames)

	err := logic.Poll(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, repository.ErrUpdateGames)
}

func TestLogic_PollJoinsSummaryFetchAndEmptyLinescoreErrors(t *testing.T) {
	t.Run("summary request error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
		eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
		event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "KC", "BAL", "7", "0")
		setEventStatus(&event, "STATUS_IN_PROGRESS", "in", "In Progress", "2nd", "08:30", 2, false)
		existing := repository.Game{ID: "g1", GameTime: eventTime, Quarter: "2", GameClock: "08:30"}

		mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
		mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)
		mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)
		mockRequester.EXPECT().GetGameSummary(gomock.Any(), "g1").Return(rest.SummaryResponse{}, errors.New("summary down"))

		err := logic.Poll(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "summary down")
	})

	t.Run("summary has no linescores", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		logic, mockRepo, mockRequester := newPollLogic(t, ctrl)
		eventTime := time.Date(2026, time.October, 4, 17, 0, 0, 0, time.UTC)
		event := scheduleEvent("g1", eventTime.Format(time.RFC3339), "KC", "BAL", "7", "0")
		setEventStatus(&event, "STATUS_FINAL", "post", "Final", "Final", "0:00", 4, true)
		existing := repository.Game{ID: "g1", GameTime: eventTime, Quarter: "F", GameClock: "Final"}

		mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{event}}, nil)
		mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{existing}, nil)
		mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(quarterRows("g1", map[string][4]int{"BAL": {0, 0, 0, 0}, "KC": {0, 0, 0, 0}}), nil)
		mockRequester.EXPECT().GetGameSummary(gomock.Any(), "g1").Return(rest.SummaryResponse{}, nil)

		err := logic.Poll(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "contains no linescores")
	})
}

func TestSummaryQuarterScores_IgnoresUnknownTeamsAndBlankValues(t *testing.T) {
	summary := testSummaryResponse(t, `{"header":{"competitions":[{"competitors":[
		{"homeAway":"home","team":{"abbreviation":"KC"},"linescores":[{"displayValue":"7"},{"displayValue":" "},{"displayValue":"bad"}]},
		{"homeAway":"away","team":{"abbreviation":"TBD"},"linescores":[{"displayValue":"14"}]}
	]}]}}`)
	scores := summaryQuarterScores("g1", summary)
	assert.Equal(t, []repository.GameQuarterScore{
		{GameID: "g1", TeamID: "KC", Quarter: "1", Score: 7},
		{GameID: "g1", TeamID: "KC", Quarter: "3", Score: 0},
	}, scores)

	assert.Empty(t, summaryQuarterScores("g1", rest.SummaryResponse{}))
}

func TestLogic_PollSkipsInvalidEventRows(t *testing.T) {
	ctrl := gomock.NewController(t)
	logic, mockRepo, mockRequester := newPollLogic(t, ctrl)

	// Event with no competitions is skipped by parseEvent; no DB writes occur.
	bad := rest.Event{ID: "bad"}
	mockRequester.EXPECT().GetScoreboardContext(gomock.Any()).Return(rest.ScoreboardResponse{Events: []rest.Event{bad}}, nil)
	mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return(nil, nil)
	mockRepo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)

	require.NoError(t, logic.Poll(context.Background()))
}
