package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	"github.com/rmarken5/mini-score/service/internal/scoreboard"
	"github.com/rs/zerolog"
)

type routerMLBFacade struct {
	scores string
	err    error
}

func (f *routerMLBFacade) ProcessScores(ctx context.Context, date time.Time) (string, error) {
	return f.scores, f.err
}

func (f *routerMLBFacade) ProcessScoresCompact(ctx context.Context, date time.Time) (string, error) {
	return f.scores, f.err
}

type routerMLBScoreboardFacade struct {
	routerMLBFacade
	board scoreboard.Board
}

func (f *routerMLBScoreboardFacade) Scoreboard(ctx context.Context, date time.Time) (scoreboard.Board, error) {
	return f.board, nil
}

func TestListenAddr(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		t.Setenv("ADDR", "")
		t.Setenv("PORT", "")
		if got := listenAddr(); got != ":8080" {
			t.Fatalf("listenAddr() = %q, want :8080", got)
		}
	})
	t.Run("ADDR", func(t *testing.T) {
		t.Setenv("ADDR", ":9090")
		t.Setenv("PORT", "")
		if got := listenAddr(); got != ":9090" {
			t.Fatalf("listenAddr() = %q, want :9090", got)
		}
	})
	t.Run("PORT number", func(t *testing.T) {
		t.Setenv("ADDR", "")
		t.Setenv("PORT", "3000")
		if got := listenAddr(); got != ":3000" {
			t.Fatalf("listenAddr() = %q, want :3000", got)
		}
	})
	t.Run("PORT with colon", func(t *testing.T) {
		t.Setenv("ADDR", "")
		t.Setenv("PORT", ":3001")
		if got := listenAddr(); got != ":3001" {
			t.Fatalf("listenAddr() = %q, want :3001", got)
		}
	})
	t.Run("ADDR wins over PORT", func(t *testing.T) {
		t.Setenv("ADDR", "127.0.0.1:9090")
		t.Setenv("PORT", "3000")
		if got := listenAddr(); got != "127.0.0.1:9090" {
			t.Fatalf("listenAddr() = %q, want 127.0.0.1:9090", got)
		}
	})
}

func newMockDB(t *testing.T) (*sqlx.DB, sqlmock.Sqlmock) {
	t.Helper()
	mockDB, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("sqlmock.New() error = %v", err)
	}
	t.Cleanup(func() { _ = mockDB.Close() })
	return sqlx.NewDb(mockDB, "postgres"), mock
}

func TestHealthEndpoints(t *testing.T) {
	logger := zerolog.New(io.Discard)

	t.Run("healthz", func(t *testing.T) {
		e := newRouter(logger, nil, nil, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if rec.Body.String() != "ok" {
			t.Fatalf("body = %q, want ok", rec.Body.String())
		}
	})

	t.Run("readyz ok", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectPing()
		e := newRouter(logger, db, nil, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
		}
		if rec.Body.String() != "ok" {
			t.Fatalf("body = %q, want ok", rec.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet SQL expectations: %v", err)
		}
	})

	t.Run("readyz database failure", func(t *testing.T) {
		db, mock := newMockDB(t)
		mock.ExpectPing().WillReturnError(errors.New("database down"))
		e := newRouter(logger, db, nil, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}
		if rec.Body.String() != "not ready" {
			t.Fatalf("body = %q, want not ready", rec.Body.String())
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet SQL expectations: %v", err)
		}
	})
}

func TestHTTPErrorHandler(t *testing.T) {
	logger := zerolog.New(io.Discard)
	e := echo.New()
	e.HTTPErrorHandler = newHTTPErrorHandler(logger)
	e.GET("/bad-request", func(c echo.Context) error {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid input")
	})
	e.GET("/internal", func(c echo.Context) error {
		return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(errors.New("secret internal detail"))
	})
	e.GET("/raw-internal", func(c echo.Context) error {
		return errors.New("raw secret detail")
	})

	testCases := map[string]struct {
		path        string
		wantStatus  int
		wantBody    string
		notInBodies []string
	}{
		"validation error keeps clear message": {
			path:       "/bad-request",
			wantStatus: http.StatusBadRequest,
			wantBody:   "invalid input",
		},
		"wrapped internal error is generic": {
			path:        "/internal",
			wantStatus:  http.StatusInternalServerError,
			wantBody:    "Internal Server Error",
			notInBodies: []string{"secret internal detail"},
		},
		"raw internal error is generic": {
			path:        "/raw-internal",
			wantStatus:  http.StatusInternalServerError,
			wantBody:    "Internal Server Error",
			notInBodies: []string{"raw secret detail"},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			body := rec.Body.String()
			if !strings.Contains(body, tc.wantBody) {
				t.Errorf("body = %q, want it to contain %q", body, tc.wantBody)
			}
			for _, secret := range tc.notInBodies {
				if strings.Contains(body, secret) {
					t.Errorf("body = %q leaked internal detail %q", body, secret)
				}
			}
		})
	}
}

func TestRouterInvalidDateReturnsBadRequest(t *testing.T) {
	e := newRouter(zerolog.New(io.Discard), nil, nil, nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/mlb/not-a-date", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), "invalid date") {
		t.Fatalf("body = %q, want it to mention invalid date", rec.Body.String())
	}
}

func TestGzipMinLength(t *testing.T) {
	tinyBody := "Mar, 04 2025\nok\n"
	if len(tinyBody) >= 256 {
		t.Fatalf("test fixture tinyBody length = %d, want < 256", len(tinyBody))
	}
	largeBody := strings.Repeat("NYY@BOS 3-2 Final\n", 40)
	if len(largeBody) < 256 {
		t.Fatalf("test fixture largeBody length = %d, want >= 256", len(largeBody))
	}

	t.Run("tiny response is not gzipped", func(t *testing.T) {
		e := newRouter(zerolog.New(io.Discard), nil, &routerMLBFacade{scores: tinyBody}, nil)
		req := httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Errorf("Content-Encoding = %q, want empty for tiny response", got)
		}
		if got := rec.Body.String(); got != tinyBody {
			t.Errorf("body = %q, want %q", got, tinyBody)
		}
	})

	t.Run("large response is gzipped", func(t *testing.T) {
		e := newRouter(zerolog.New(io.Discard), nil, &routerMLBFacade{scores: largeBody}, nil)
		req := httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
			t.Fatalf("Content-Encoding = %q, want gzip", got)
		}
		zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Fatalf("gzip.NewReader() error = %v", err)
		}
		defer func() { _ = zr.Close() }()
		decoded, err := io.ReadAll(zr)
		if err != nil {
			t.Fatalf("reading gzip body: %v", err)
		}
		if string(decoded) != largeBody {
			t.Errorf("decoded body = %q, want %q", string(decoded), largeBody)
		}
	})
}

func TestConditionalGetThroughGzipMiddleware(t *testing.T) {
	body := strings.Repeat("NYY@BOS 3-2 Final\n", 40)
	e := newRouter(zerolog.New(io.Discard), nil, &routerMLBFacade{scores: body}, nil)

	req := httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag")
	}
	vary := strings.ToLower(strings.Join(rec.Header().Values("Vary"), ", "))
	for _, want := range []string{"accept-encoding", "user-agent"} {
		if !strings.Contains(vary, want) {
			t.Errorf("Vary = %q, want it to contain %q", vary, want)
		}
		if strings.Count(vary, want) != 1 {
			t.Errorf("Vary = %q contains %q %d times, want once", vary, want, strings.Count(vary, want))
		}
	}

	condReq := httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil)
	condReq.Header.Set("Accept-Encoding", "gzip")
	condReq.Header.Set("If-None-Match", etag)
	condRec := httptest.NewRecorder()
	e.ServeHTTP(condRec, condReq)
	if condRec.Code != http.StatusNotModified {
		t.Fatalf("conditional status = %d, want %d (body: %s)", condRec.Code, http.StatusNotModified, condRec.Body.String())
	}
	if condRec.Body.Len() != 0 {
		t.Errorf("304 body length = %d, want 0", condRec.Body.Len())
	}
	if got := condRec.Header().Get("Content-Encoding"); got != "" {
		t.Errorf("304 Content-Encoding = %q, want empty", got)
	}
	if got := condRec.Header().Get("ETag"); got != etag {
		t.Errorf("304 ETag = %q, want %q", got, etag)
	}
	if condRec.Header().Get("Cache-Control") == "" {
		t.Error("304 missing Cache-Control")
	}
	condVary := strings.ToLower(strings.Join(condRec.Header().Values("Vary"), ", "))
	for _, want := range []string{"accept-encoding", "user-agent"} {
		if !strings.Contains(condVary, want) {
			t.Errorf("304 Vary = %q, want it to contain %q", condVary, want)
		}
	}
}

func TestRequestLoggerSkipsSuccessfulProbes(t *testing.T) {
	var logBuf bytes.Buffer
	logger := zerolog.New(&logBuf)
	e := newRouter(logger, nil, &routerMLBFacade{scores: "ok"}, nil)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want %d", rec.Code, http.StatusOK)
	}
	if logBuf.Len() != 0 {
		t.Fatalf("successful /health logged: %s", logBuf.String())
	}

	failRec := httptest.NewRecorder()
	e.ServeHTTP(failRec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if failRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz status = %d, want %d", failRec.Code, http.StatusServiceUnavailable)
	}
	if logBuf.Len() == 0 {
		t.Fatal("failed /readyz was not logged")
	}

	logBuf.Reset()
	mlbRec := httptest.NewRecorder()
	e.ServeHTTP(mlbRec, httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil))
	if mlbRec.Code != http.StatusOK {
		t.Fatalf("mlb status = %d, want %d", mlbRec.Code, http.StatusOK)
	}
	if got := logBuf.String(); !strings.Contains(got, `"path":"/mlb/2025-03-04"`) {
		t.Errorf("normal request log = %q, want path logged", got)
	}
}

func TestRouterV1ScoreboardJSON(t *testing.T) {
	date := time.Date(2026, time.December, 30, 0, 0, 0, 0, time.UTC)
	board := scoreboard.NewBoard(date, scoreboard.LeagueMLB, []scoreboard.Game{{
		ID:        "745123",
		StartTime: time.Date(2026, time.December, 31, 1, 15, 0, 0, time.UTC),
		Away:      scoreboard.Team{Abbr: "BAL", Score: 0},
		Home:      scoreboard.Team{Abbr: "CIN", Score: 0},
		Status:    scoreboard.StatusPre,
		Detail:    "8:15 PM",
	}})

	t.Run("GET JSON with CORS headers", func(t *testing.T) {
		e := newRouter(zerolog.New(io.Discard), nil, &routerMLBScoreboardFacade{board: board}, nil)
		req := httptest.NewRequest(http.MethodGet, "/v1/mlb/2026-12-30", nil)
		req.Header.Set(echo.HeaderOrigin, "https://expo.example")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Errorf("Content-Type = %q, want application/json; charset=utf-8", got)
		}
		if !strings.Contains(rec.Body.String(), `"league":"mlb"`) {
			t.Errorf("body = %q, want league mlb", rec.Body.String())
		}
		if got := rec.Header().Get(echo.HeaderAccessControlAllowOrigin); got != "*" {
			t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
		}
		if got := rec.Header().Get(echo.HeaderAccessControlExposeHeaders); !strings.Contains(got, "ETag") {
			t.Errorf("Access-Control-Expose-Headers = %q, want ETag", got)
		}
		if rec.Header().Get("ETag") == "" {
			t.Error("missing ETag")
		}
		if rec.Header().Get("Cache-Control") == "" {
			t.Error("missing Cache-Control")
		}
	})

	t.Run("OPTIONS preflight", func(t *testing.T) {
		e := newRouter(zerolog.New(io.Discard), nil, &routerMLBScoreboardFacade{board: board}, nil)
		req := httptest.NewRequest(http.MethodOptions, "/v1/mlb", nil)
		req.Header.Set(echo.HeaderOrigin, "https://expo.example")
		req.Header.Set(echo.HeaderAccessControlRequestMethod, http.MethodGet)
		req.Header.Set(echo.HeaderAccessControlRequestHeaders, "if-none-match")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusNoContent, rec.Body.String())
		}
		if got := rec.Header().Get(echo.HeaderAccessControlAllowOrigin); got != "*" {
			t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
		}
		if got := rec.Header().Get(echo.HeaderAccessControlAllowMethods); !strings.Contains(got, "GET") {
			t.Errorf("Access-Control-Allow-Methods = %q, want GET", got)
		}
		if got := strings.ToLower(rec.Header().Get(echo.HeaderAccessControlAllowHeaders)); !strings.Contains(got, "if-none-match") {
			t.Errorf("Access-Control-Allow-Headers = %q, want if-none-match", got)
		}
		if got := rec.Header().Get(echo.HeaderAccessControlMaxAge); got != "86400" {
			t.Errorf("Access-Control-Max-Age = %q, want 86400", got)
		}
	})

	t.Run("501 when facade lacks structured method", func(t *testing.T) {
		e := newRouter(zerolog.New(io.Discard), nil, &routerMLBFacade{scores: "ok"}, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/mlb/2026-12-30", nil))
		if rec.Code != http.StatusNotImplemented {
			t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusNotImplemented, rec.Body.String())
		}
	})

	t.Run("gzip middleware applies to large v1 response", func(t *testing.T) {
		longDetail := strings.Repeat("Delayed ", 40)
		largeGames := make([]scoreboard.Game, 0, 4)
		for i := 0; i < 4; i++ {
			largeGames = append(largeGames, scoreboard.Game{
				ID:        strings.Repeat("9", 20),
				StartTime: time.Date(2026, time.December, 31, 1, 15, 0, 0, time.UTC),
				Away:      scoreboard.Team{Abbr: "BAL", Score: 3},
				Home:      scoreboard.Team{Abbr: "CIN", Score: 4},
				Status:    scoreboard.StatusDelayed,
				Detail:    longDetail,
			})
		}
		largeBoard := scoreboard.NewBoard(date, scoreboard.LeagueMLB, largeGames)
		e := newRouter(zerolog.New(io.Discard), nil, &routerMLBScoreboardFacade{board: largeBoard}, nil)
		req := httptest.NewRequest(http.MethodGet, "/v1/mlb/2026-12-30", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
			t.Fatalf("Content-Encoding = %q, want gzip", got)
		}
		zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Fatalf("gzip.NewReader() error = %v", err)
		}
		defer func() { _ = zr.Close() }()
		decoded, err := io.ReadAll(zr)
		if err != nil {
			t.Fatalf("reading gzip body: %v", err)
		}
		if !strings.Contains(string(decoded), `"league":"mlb"`) {
			t.Errorf("decoded body missing league: %s", decoded)
		}
	})
}
