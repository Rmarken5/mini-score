package fetcher

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed test-data/schedule-hydrated.json
var hydratedScheduleResp []byte

func TestFetcher_FetchScoreDays_MapsHydratedSchedule(t *testing.T) {
	var gotPath, gotDate, gotHydrate, gotGameTypes string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotDate = r.URL.Query().Get("date")
		gotHydrate = r.URL.Query().Get("hydrate")
		gotGameTypes = r.URL.Query().Get("gameTypes")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(hydratedScheduleResp)
	}))
	defer server.Close()

	f := &Fetcher{apiURL: server.URL, httpClient: server.Client()}
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	scores, err := f.FetchScoreDays(context.Background(), date)
	require.NoError(t, err)
	require.Len(t, scores, 2)

	assert.Equal(t, "/api/v1/schedule", gotPath)
	assert.Equal(t, "2024-07-04", gotDate)
	assert.Equal(t, "linescore,team", gotHydrate)
	assert.Equal(t, "E,S,R,A,F,D,L,W", gotGameTypes)

	final := scores[0]
	assert.Equal(t, "NYM", final.GameData.Teams.Away.Abbreviation)
	assert.Equal(t, "WSH", final.GameData.Teams.Home.Abbreviation)
	assert.Equal(t, "New York Mets", final.GameData.Teams.Away.Name)
	assert.Equal(t, "Nationals", final.GameData.Teams.Home.TeamName)
	assert.Equal(t, "F", final.GameData.Status.StatusCode)
	assert.Equal(t, "Final", final.GameData.Status.DetailedState)
	assert.Equal(t, "11:05", final.GameData.DateTime.Time)
	assert.Equal(t, "AM", final.GameData.DateTime.AMPM)
	assert.Equal(t, time.Date(2024, time.July, 4, 15, 5, 0, 0, time.UTC), final.GameData.DateTime.DateTime.UTC())
	assert.Equal(t, "2024-07-04", final.GameData.DateTime.OfficialDate)
	assert.Equal(t, 9, final.LiveData.Linescore.CurrentInning)
	assert.Equal(t, "9th", final.LiveData.Linescore.CurrentInningOrdinal)
	assert.Equal(t, "Top", final.LiveData.Linescore.InningHalf)
	assert.Equal(t, 9, final.LiveData.Linescore.ScheduledInnings)
	assert.Equal(t, 1, final.LiveData.Linescore.Teams.Home.Runs)
	assert.Equal(t, 5, final.LiveData.Linescore.Teams.Home.Hits)
	assert.Equal(t, 0, final.LiveData.Linescore.Teams.Home.Errors)
	assert.Equal(t, 0, final.LiveData.Linescore.Teams.Away.Runs)
	require.Len(t, final.LiveData.Linescore.Innings, 9)
	assert.Equal(t, 1, final.LiveData.Linescore.Innings[0].Num)
	assert.Equal(t, "1st", final.LiveData.Linescore.Innings[0].OrdinalNum)
	assert.Equal(t, 9, final.LiveData.Linescore.Innings[8].Num)
	assert.Equal(t, 1, final.LiveData.Linescore.Innings[7].Home.Runs)

	scheduled := scores[1]
	assert.Equal(t, "TOR", scheduled.GameData.Teams.Away.Abbreviation)
	assert.Equal(t, "BAL", scheduled.GameData.Teams.Home.Abbreviation)
	assert.Equal(t, "S", scheduled.GameData.Status.StatusCode)
	assert.Equal(t, "Scheduled", scheduled.GameData.Status.DetailedState)
	assert.Equal(t, "1:35", scheduled.GameData.DateTime.Time)
	assert.Equal(t, "PM", scheduled.GameData.DateTime.AMPM)
	assert.Empty(t, scheduled.LiveData.Linescore.Innings)
	assert.Equal(t, 9, scheduled.LiveData.Linescore.ScheduledInnings)
}

func TestFetcher_FetchScoreDays_SkipsMalformedGamesAndKeepsDoubleheader(t *testing.T) {
	body := `{"dates":[{"date":"2024-07-04","games":[
		{"gamePk":1,"gameNumber":1,"gameDate":"2024-07-04T17:05:00Z","status":{"statusCode":"S","detailedState":"Scheduled"},"teams":{"away":{"team":{"abbreviation":"AAA","teamName":"A"}},"home":{"team":{"abbreviation":"BBB","teamName":"B"}}}},
		{"gamePk":2,"gameNumber":1,"gameDate":"2024-07-04T17:05:00Z","status":{"statusCode":"S","detailedState":"Scheduled"},"teams":{"away":{"team":{"abbreviation":"AAA","teamName":"A"}},"home":{"team":{"abbreviation":"BBB","teamName":"B"}}}},
		{"gamePk":3,"gameDate":"2024-07-04T20:05:00Z","status":{"statusCode":"S"},"teams":{"away":{"team":{"abbreviation":"AAA"}},"home":{"team":{}}}},
		{"gameNumber":2,"gameDate":"2024-07-04T20:05:00Z","status":{"statusCode":"S"},"teams":{"away":{"team":{"abbreviation":"AAA"}},"home":{"team":{"abbreviation":"BBB"}}}},
		{"gamePk":4,"gameDate":"not-a-date","status":{"statusCode":"S"},"teams":{"away":{"team":{"abbreviation":"AAA"}},"home":{"team":{"abbreviation":"BBB"}}}},
		{"gamePk":5,"gameDate":"2024-07-04T20:05:00Z","status":{"statusCode":"S"},"teams":{"away":{"team":{"abbreviation":"CCC"}},"home":{"team":{"abbreviation":"DDD"}}}}
	]}]}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	f := &Fetcher{apiURL: server.URL, httpClient: server.Client()}
	scores, err := f.FetchScoreDays(context.Background(), time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Len(t, scores, 3)
	assert.Equal(t, "AAA", scores[0].GameData.Teams.Away.Abbreviation)
	assert.Equal(t, "BBB", scores[0].GameData.Teams.Home.Abbreviation)
	assert.Equal(t, "AAA", scores[1].GameData.Teams.Away.Abbreviation)
	assert.Equal(t, "CCC", scores[2].GameData.Teams.Away.Abbreviation)
}

func TestFetcher_FetchScoreDays_Non200(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	f := &Fetcher{apiURL: server.URL, httpClient: server.Client()}
	_, err := f.FetchScoreDays(context.Background(), time.Now())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}

func TestFetcher_FetchScoreDays_InvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{not json`))
	}))
	defer server.Close()

	f := &Fetcher{apiURL: server.URL, httpClient: server.Client()}
	_, err := f.FetchScoreDays(context.Background(), time.Now())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshalling")
}

func TestFetcher_FetchScoreDays_ContextCancellation(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		cancel()
	}()

	f := &Fetcher{apiURL: server.URL, httpClient: server.Client()}
	_, err := f.FetchScoreDays(ctx, time.Now())
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.Canceled), "expected context.Canceled, got %v", err)
}

func TestFetcher_FetchScoreRange_UsesRangeParamsAndMaps(t *testing.T) {
	var gotStart, gotEnd, gotDate, gotHydrate string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotStart = r.URL.Query().Get("startDate")
		gotEnd = r.URL.Query().Get("endDate")
		gotDate = r.URL.Query().Get("date")
		gotHydrate = r.URL.Query().Get("hydrate")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(hydratedScheduleResp)
	}))
	defer server.Close()

	f := &Fetcher{apiURL: server.URL, httpClient: server.Client()}
	scores, err := f.FetchScoreRange(context.Background(),
		time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC),
		time.Date(2024, time.July, 6, 0, 0, 0, 0, time.UTC),
	)
	require.NoError(t, err)
	require.Len(t, scores, 2)
	assert.Equal(t, "2024-07-04", gotStart)
	assert.Equal(t, "2024-07-06", gotEnd)
	assert.Empty(t, gotDate)
	assert.Equal(t, "linescore,team", gotHydrate)
	assert.Equal(t, 744834, scores[0].GamePk)
	assert.Equal(t, 854284, scores[1].GamePk)
}
