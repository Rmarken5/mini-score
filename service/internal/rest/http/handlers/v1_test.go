package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	nflfacade "github.com/rmarken5/mini-score/service/internal/nfl/logic/rest"
	"github.com/rmarken5/mini-score/service/internal/scoreboard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type legacyMLBFacade struct{}

func (legacyMLBFacade) ProcessScores(context.Context, time.Time) (string, error) {
	return "", nil
}

type legacyNFLFacade struct{}

func (legacyNFLFacade) GetScoreboardForDate(time.Time) (nflfacade.Scores, error) {
	return nil, nil
}

func addV1Routes(e *echo.Echo, s *Server) {
	v1 := e.Group("/v1", middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins:  []string{"*"},
		AllowMethods:  []string{http.MethodGet, http.MethodHead, http.MethodOptions},
		AllowHeaders:  []string{"If-None-Match", echo.HeaderContentType},
		ExposeHeaders: []string{"ETag"},
		MaxAge:        86400,
	}))
	v1.GET("/mlb/:date", s.BaseballScoreboardJSON)
	v1.GET("/mlb", s.BaseballScoreboardJSON)
	v1.GET("/nfl/:date", s.FootballScoreboardJSON)
	v1.GET("/nfl", s.FootballScoreboardJSON)
}

func sampleV1Board(date time.Time, league scoreboard.League) scoreboard.Board {
	return scoreboard.NewBoard(date, league, []scoreboard.Game{{
		ID:        "401772123",
		StartTime: time.Date(2026, time.December, 31, 1, 15, 0, 0, time.UTC),
		Away:      scoreboard.Team{Abbr: "BAL", Score: 0},
		Home:      scoreboard.Team{Abbr: "CIN", Score: 0},
		Status:    scoreboard.StatusPre,
		Detail:    "Thu, 8:15 PM",
	}})
}

func TestV1ScoreboardJSON_MLB(t *testing.T) {
	date := time.Date(2026, time.December, 30, 0, 0, 0, 0, time.UTC)
	mlb := &fakeMLBFacade{board: sampleV1Board(date, scoreboard.LeagueMLB)}
	e := newTestEcho(mlb, nil)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/mlb/2026-12-30", nil))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.True(t, mlb.boardCalled)
	assert.Equal(t, "2026-12-30", mlb.boardGot.Format(layout))
	assert.Equal(t, contentTypeJSON, rec.Header().Get("Content-Type"))
	want := `{"date":"2026-12-30","league":"mlb","games":[{"id":"401772123","startTime":"2026-12-31T01:15:00Z","away":{"abbr":"BAL","score":0},"home":{"abbr":"CIN","score":0},"status":"pre","detail":"Thu, 8:15 PM"}]}`
	assert.Equal(t, want, rec.Body.String())
	assert.Equal(t, computeETag("mlb:json", rec.Body.Bytes()), rec.Header().Get("ETag"))
}

func TestV1ScoreboardJSON_NFL(t *testing.T) {
	date := time.Date(2026, time.December, 30, 0, 0, 0, 0, time.UTC)
	nfl := &fakeNFLFacade{board: sampleV1Board(date, scoreboard.LeagueNFL)}
	e := newTestEcho(nil, nfl)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/nfl/2026-12-30", nil))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.True(t, nfl.boardCalled)
	assert.Equal(t, "2026-12-30", nfl.boardGot.Format(layout))
	assert.Equal(t, contentTypeJSON, rec.Header().Get("Content-Type"))
	want := `{"date":"2026-12-30","league":"nfl","games":[{"id":"401772123","startTime":"2026-12-31T01:15:00Z","away":{"abbr":"BAL","score":0},"home":{"abbr":"CIN","score":0},"status":"pre","detail":"Thu, 8:15 PM"}]}`
	assert.Equal(t, want, rec.Body.String())
	assert.Equal(t, computeETag("nfl:json", rec.Body.Bytes()), rec.Header().Get("ETag"))
}

func TestV1ScoreboardJSON_NoDateDefaultsToTodayWithEmptyArray(t *testing.T) {
	today := time.Now()
	testCases := []struct {
		name   string
		path   string
		league scoreboard.League
	}{
		{name: "mlb", path: "/v1/mlb", league: scoreboard.LeagueMLB},
		{name: "nfl", path: "/v1/nfl", league: scoreboard.LeagueNFL},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			board := scoreboard.NewBoard(today, tc.league, nil)
			var e *echo.Echo
			var fakeMLB *fakeMLBFacade
			var fakeNFL *fakeNFLFacade
			var gotDate time.Time
			if tc.league == scoreboard.LeagueMLB {
				fakeMLB = &fakeMLBFacade{board: board}
				e = newTestEcho(fakeMLB, nil)
			} else {
				fakeNFL = &fakeNFLFacade{board: board}
				e = newTestEcho(nil, fakeNFL)
			}

			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			if fakeMLB != nil {
				assert.True(t, fakeMLB.boardCalled)
				gotDate = fakeMLB.boardGot
			}
			if fakeNFL != nil {
				assert.True(t, fakeNFL.boardCalled)
				gotDate = fakeNFL.boardGot
			}

			assert.Equal(t, today.Format(layout), gotDate.Format(layout))
			assert.Equal(t, contentTypeJSON, rec.Header().Get("Content-Type"))
			assert.Equal(t, cacheControlShort, rec.Header().Get("Cache-Control"))
			assert.Contains(t, rec.Body.String(), `"games":[]`)

			var decoded map[string]any
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &decoded))
			assert.Equal(t, today.Format(layout), decoded["date"])
			assert.Equal(t, string(tc.league), decoded["league"])
			games, ok := decoded["games"].([]any)
			require.True(t, ok, "games must be a JSON array")
			assert.Empty(t, games)
		})
	}
}

func TestV1ScoreboardJSON_ConditionalGetAndHeaders(t *testing.T) {
	mlb := &fakeMLBFacade{board: sampleV1Board(time.Date(2025, time.March, 4, 0, 0, 0, 0, time.UTC), scoreboard.LeagueMLB)}
	e := newTestEcho(mlb, nil)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/mlb/2025-03-04", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	etag := rec.Header().Get("ETag")
	require.NotEmpty(t, etag)
	assert.True(t, strings.HasPrefix(etag, `"`) && strings.HasSuffix(etag, `"`) && len(etag) >= 3)
	assert.Equal(t, cacheControlImmutable, rec.Header().Get("Cache-Control"))
	assert.Equal(t, computeETag("mlb:json", rec.Body.Bytes()), etag)

	vary := strings.ToLower(headerValuesJoined(rec.Header(), "Vary"))
	for _, want := range []string{"accept-encoding", "user-agent"} {
		assert.Contains(t, vary, want)
		assert.Equal(t, 1, strings.Count(vary, want), "Vary = %q", vary)
	}

	condReq := httptest.NewRequest(http.MethodGet, "/v1/mlb/2025-03-04", nil)
	condReq.Header.Set("If-None-Match", etag)
	condRec := httptest.NewRecorder()
	e.ServeHTTP(condRec, condReq)
	require.Equal(t, http.StatusNotModified, condRec.Code)
	assert.Empty(t, condRec.Body.String())
	assert.Equal(t, etag, condRec.Header().Get("ETag"))
	assert.Equal(t, cacheControlImmutable, condRec.Header().Get("Cache-Control"))
	condVary := strings.ToLower(headerValuesJoined(condRec.Header(), "Vary"))
	for _, want := range []string{"accept-encoding", "user-agent"} {
		assert.Contains(t, condVary, want)
		assert.Equal(t, 1, strings.Count(condVary, want), "Vary = %q", condVary)
	}
}

func TestV1ScoreboardJSON_CacheControlIsDayBasedForBothLeagues(t *testing.T) {
	now := time.Now().UTC()
	past := now.AddDate(0, 0, -2).Format(layout)
	today := now.Format(layout)
	future := now.AddDate(0, 0, 2).Format(layout)

	testCases := []struct {
		name string
		path string
		want string
	}{
		{name: "past day immutable", path: "/" + past, want: cacheControlImmutable},
		{name: "today short", path: "/" + today, want: cacheControlShort},
		{name: "future short", path: "/" + future, want: cacheControlShort},
		{name: "no date short", path: "", want: cacheControlShort},
	}

	for _, league := range []scoreboard.League{scoreboard.LeagueMLB, scoreboard.LeagueNFL} {
		for _, tc := range testCases {
			t.Run(string(league)+"/"+tc.name, func(t *testing.T) {
				board := sampleV1Board(time.Now(), league)
				var e *echo.Echo
				if league == scoreboard.LeagueMLB {
					e = newTestEcho(&fakeMLBFacade{board: board}, nil)
				} else {
					e = newTestEcho(nil, &fakeNFLFacade{board: board})
				}
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/"+string(league)+tc.path, nil))
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				assert.Equal(t, tc.want, rec.Header().Get("Cache-Control"))
			})
		}
	}
}

func TestV1ScoreboardJSON_InvalidDateReturnsBadRequest(t *testing.T) {
	mlb := &fakeMLBFacade{}
	nfl := &fakeNFLFacade{}
	e := newTestEcho(mlb, nfl)

	for _, route := range []string{
		"/v1/mlb/not-a-date",
		"/v1/mlb/2025-13-40",
		"/v1/nfl/not-a-date",
		"/v1/nfl/2025-13-40",
	} {
		t.Run(route, func(t *testing.T) {
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route, nil))
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Body.String(), "invalid date")
		})
	}
	assert.False(t, mlb.boardCalled)
	assert.False(t, nfl.boardCalled)
	assert.False(t, mlb.called)
	assert.False(t, nfl.called)
}

func TestV1ScoreboardJSON_InternalErrorIsSanitized(t *testing.T) {
	secret := "secret v1 failure"

	testCases := []struct {
		name string
		path string
		echo *echo.Echo
	}{
		{
			name: "mlb",
			path: "/v1/mlb/2025-03-04",
			echo: newTestEcho(&fakeMLBFacade{boardErr: errors.New(secret)}, nil),
		},
		{
			name: "nfl",
			path: "/v1/nfl/2025-03-04",
			echo: newTestEcho(nil, &fakeNFLFacade{boardErr: errors.New(secret)}),
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.echo.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			require.Equal(t, http.StatusInternalServerError, rec.Code)
			assert.NotContains(t, rec.Body.String(), secret)
		})
	}

	t.Run("preserves internal error on HTTPError", func(t *testing.T) {
		s := NewServer(&fakeMLBFacade{boardErr: errors.New(secret)}, nil)
		e := echo.New()
		req := httptest.NewRequest(http.MethodGet, "/v1/mlb/2025-03-04", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames("date")
		c.SetParamValues("2025-03-04")

		err := s.BaseballScoreboardJSON(c)
		var he *echo.HTTPError
		require.ErrorAs(t, err, &he)
		assert.Equal(t, http.StatusInternalServerError, he.Code)
		assert.NotNil(t, he.Internal)
	})
}

func TestV1ScoreboardJSON_NotImplemented(t *testing.T) {
	e := newTestEcho(legacyMLBFacade{}, legacyNFLFacade{})
	for _, path := range []string{"/v1/mlb/2025-03-04", "/v1/nfl/2025-03-04"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			require.Equal(t, http.StatusNotImplemented, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Body.String(), "not supported")
		})
	}
}

func TestV1ScoreboardJSON_CORSOnlyOnV1(t *testing.T) {
	mlb := &fakeMLBFacade{
		board:  sampleV1Board(time.Date(2025, time.March, 4, 0, 0, 0, 0, time.UTC), scoreboard.LeagueMLB),
		scores: "board",
	}
	e := newTestEcho(mlb, &fakeNFLFacade{})

	t.Run("simple GET exposes ETag", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/mlb/2025-03-04", nil)
		req.Header.Set(echo.HeaderOrigin, "https://expo.example")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "*", rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
		assert.Contains(t, rec.Header().Get(echo.HeaderAccessControlExposeHeaders), "ETag")
		vary := strings.ToLower(headerValuesJoined(rec.Header(), "Vary"))
		assert.Contains(t, vary, "origin")
		assert.Contains(t, vary, "accept-encoding")
		assert.Contains(t, vary, "user-agent")
	})

	t.Run("preflight OPTIONS", func(t *testing.T) {
		for _, path := range []string{"/v1/mlb", "/v1/nfl/2025-03-04"} {
			req := httptest.NewRequest(http.MethodOptions, path, nil)
			req.Header.Set(echo.HeaderOrigin, "https://expo.example")
			req.Header.Set(echo.HeaderAccessControlRequestMethod, http.MethodGet)
			req.Header.Set(echo.HeaderAccessControlRequestHeaders, "if-none-match")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			require.Equal(t, http.StatusNoContent, rec.Code, path)
			assert.Equal(t, "*", rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
			allowMethods := rec.Header().Get(echo.HeaderAccessControlAllowMethods)
			for _, method := range []string{"GET", "HEAD", "OPTIONS"} {
				assert.Contains(t, allowMethods, method)
			}
			allowHeaders := strings.ToLower(rec.Header().Get(echo.HeaderAccessControlAllowHeaders))
			assert.Contains(t, allowHeaders, "if-none-match")
			assert.Equal(t, "86400", rec.Header().Get(echo.HeaderAccessControlMaxAge))
			vary := strings.ToLower(headerValuesJoined(rec.Header(), "Vary"))
			assert.Contains(t, vary, "origin")
			assert.Contains(t, vary, "access-control-request-method")
			assert.Contains(t, vary, "access-control-request-headers")
		}
	})

	t.Run("text route has no CORS headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil)
		req.Header.Set(echo.HeaderOrigin, "https://expo.example")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
		assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlExposeHeaders))
	})
}

func TestV1ScoreboardJSON_MLBInningsField(t *testing.T) {
	date := time.Date(2026, time.June, 15, 0, 0, 0, 0, time.UTC)
	board := scoreboard.NewBoard(date, scoreboard.LeagueMLB, []scoreboard.Game{{
		ID:        "823452",
		StartTime: time.Date(2026, time.June, 15, 22, 40, 0, 0, time.UTC),
		Away:      scoreboard.Team{Abbr: "MIA", Score: 0},
		Home:      scoreboard.Team{Abbr: "PHI", Score: 7},
		Status:    scoreboard.StatusFinal,
		Detail:    "Final",
		Innings: &scoreboard.PeriodScores{
			Away: []int{0, 0, 0, 0, 0, 0, 0, 0, 0},
			Home: []int{0, 1, 2, 0, 2, 0, 0, 2, 0},
		},
	}})
	e := newTestEcho(&fakeMLBFacade{board: board}, nil)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/mlb/2026-06-15", nil))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	want := `{"date":"2026-06-15","league":"mlb","games":[{"id":"823452","startTime":"2026-06-15T22:40:00Z","away":{"abbr":"MIA","score":0},"home":{"abbr":"PHI","score":7},"status":"final","detail":"Final","innings":{"away":[0,0,0,0,0,0,0,0,0],"home":[0,1,2,0,2,0,0,2,0]}}]}`
	assert.Equal(t, want, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), `"quarters"`)
}

func TestV1ScoreboardJSON_NFLQuartersField(t *testing.T) {
	date := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
	board := scoreboard.NewBoard(date, scoreboard.LeagueNFL, []scoreboard.Game{{
		ID:        "401873026",
		StartTime: time.Date(2026, time.November, 1, 18, 0, 0, 0, time.UTC),
		Away:      scoreboard.Team{Abbr: "BUF", Score: 36},
		Home:      scoreboard.Team{Abbr: "BAL", Score: 10},
		Status:    scoreboard.StatusFinal,
		Detail:    "Final",
		Quarters: &scoreboard.PeriodScores{
			Away: []int{10, 6, 7, 13},
			Home: []int{7, 0, 3, 0},
		},
	}})
	e := newTestEcho(nil, &fakeNFLFacade{board: board})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/nfl/2026-11-01", nil))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	want := `{"date":"2026-11-01","league":"nfl","games":[{"id":"401873026","startTime":"2026-11-01T18:00:00Z","away":{"abbr":"BUF","score":36},"home":{"abbr":"BAL","score":10},"status":"final","detail":"Final","quarters":{"away":[10,6,7,13],"home":[7,0,3,0]}}]}`
	assert.Equal(t, want, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), `"innings"`)
}

func TestV1ScoreboardJSON_NFLPreOmitsQuartersAndInnings(t *testing.T) {
	date := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
	board := scoreboard.NewBoard(date, scoreboard.LeagueNFL, []scoreboard.Game{{
		ID:        "401873026",
		StartTime: time.Date(2026, time.November, 1, 18, 0, 0, 0, time.UTC),
		Away:      scoreboard.Team{Abbr: "BUF", Score: 0},
		Home:      scoreboard.Team{Abbr: "BAL", Score: 0},
		Status:    scoreboard.StatusPre,
		Detail:    "1:00 PM",
	}})
	e := newTestEcho(nil, &fakeNFLFacade{board: board})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/nfl/2026-11-01", nil))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	want := `{"date":"2026-11-01","league":"nfl","games":[{"id":"401873026","startTime":"2026-11-01T18:00:00Z","away":{"abbr":"BUF","score":0},"home":{"abbr":"BAL","score":0},"status":"pre","detail":"1:00 PM"}]}`
	assert.Equal(t, want, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), `"quarters"`)
	assert.NotContains(t, rec.Body.String(), `"innings"`)
}

func TestV1ScoreboardJSON_InningsOmittedWhenUnknownOrNFL(t *testing.T) {
	date := time.Date(2026, time.June, 15, 0, 0, 0, 0, time.UTC)
	game := scoreboard.Game{
		ID:        "g1",
		StartTime: time.Date(2026, time.June, 15, 22, 40, 0, 0, time.UTC),
		Away:      scoreboard.Team{Abbr: "MIA", Score: 0},
		Home:      scoreboard.Team{Abbr: "PHI", Score: 0},
		Status:    scoreboard.StatusPre,
		Detail:    "7:05 PM",
	}
	testCases := []struct {
		name   string
		league scoreboard.League
		board  scoreboard.Board
		path   string
	}{
		{
			name:   "mlb pregame",
			league: scoreboard.LeagueMLB,
			board:  scoreboard.NewBoard(date, scoreboard.LeagueMLB, []scoreboard.Game{game}),
			path:   "/v1/mlb/2026-06-15",
		},
		{
			name:   "nfl final",
			league: scoreboard.LeagueNFL,
			board: scoreboard.NewBoard(date, scoreboard.LeagueNFL, []scoreboard.Game{func() scoreboard.Game {
				g := game
				g.Status = scoreboard.StatusFinal
				g.Detail = "Final"
				return g
			}()}),
			path: "/v1/nfl/2026-06-15",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var e *echo.Echo
			if tc.league == scoreboard.LeagueMLB {
				e = newTestEcho(&fakeMLBFacade{board: tc.board}, nil)
			} else {
				e = newTestEcho(nil, &fakeNFLFacade{board: tc.board})
			}

			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.NotContains(t, rec.Body.String(), `"innings"`)
			assert.NotContains(t, rec.Body.String(), `"quarters"`)
		})
	}
}
