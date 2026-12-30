package handlers

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	mlbfacade "github.com/rmarken5/mini-score/service/internal/mlb/facade"
	nflfacade "github.com/rmarken5/mini-score/service/internal/nfl/logic/rest"
)

type fakeMLBFacade struct {
	scores string
	err    error
	called bool
	got    time.Time
}

func (f *fakeMLBFacade) ProcessScores(ctx context.Context, date time.Time) (string, error) {
	f.called = true
	f.got = date
	return f.scores, f.err
}

type fakeNFLFacade struct {
	scores nflfacade.Scores
	err    error
	called bool
	got    time.Time
}

func (f *fakeNFLFacade) GetScoreboardForDate(date time.Time) (nflfacade.Scores, error) {
	f.called = true
	f.got = date
	return f.scores, f.err
}

func newTestEcho(mlb mlbfacade.ScoreFacade, nfl nflfacade.ScoreboardFacade) *echo.Echo {
	e := echo.New()
	s := NewServer(mlb, nfl)
	idx := NewIndexHandler(log.New(io.Discard, "", 0))
	e.GET("/", idx.ServeHTTP)
	e.GET("/mlb/:date", s.PrintBaseballGames)
	e.GET("/mlb", s.PrintBaseballGames)
	e.GET("/nfl/:date", s.PrintFootballGames)
	e.GET("/nfl", s.PrintFootballGames)
	return e
}

func TestIndexHandler(t *testing.T) {
	e := newTestEcho(nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want %q", got, "text/html; charset=utf-8")
	}
	body := rec.Body.String()
	for _, want := range []string{"Mini Score", `name="robots"`, `name="title"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "<meta title=") {
		t.Errorf("body contains invalid <meta title=...> tag:\n%s", body)
	}
	if strings.ContainsAny(body, "\u201c\u201d\u2018\u2019") {
		t.Errorf("body contains curly quotes:\n%s", body)
	}
}

func TestInvalidDateReturnsBadRequest(t *testing.T) {
	mlbFacade := &fakeMLBFacade{}
	nflFacade := &fakeNFLFacade{}
	e := newTestEcho(mlbFacade, nflFacade)

	routes := []string{"/mlb/not-a-date", "/mlb/2025-13-40", "/nfl/not-a-date", "/nfl/2025-13-40"}
	for _, route := range routes {
		t.Run(route, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, route, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), "invalid date") {
				t.Errorf("body = %q, want it to mention invalid date", rec.Body.String())
			}
		})
	}
	if mlbFacade.called {
		t.Error("MLB facade was called for an invalid date")
	}
	if nflFacade.called {
		t.Error("NFL facade was called for an invalid date")
	}
}

func TestPrintBaseballGames_ValidDate(t *testing.T) {
	mlbFacade := &fakeMLBFacade{scores: "Mar, 04 2025\n"}
	e := newTestEcho(mlbFacade, nil)

	req := httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !mlbFacade.called {
		t.Fatal("MLB facade was not called")
	}
	if got := mlbFacade.got.Format("2006-01-02"); got != "2025-03-04" {
		t.Fatalf("requested date = %s, want 2025-03-04", got)
	}
	if body := rec.Body.String(); !strings.Contains(body, "Mar, 04 2025") {
		t.Errorf("body = %q, want it to include the formatted date", body)
	}
}

func TestPrintBaseballGames_InternalError(t *testing.T) {
	secret := "secret mlb failure"
	mlbFacade := &fakeMLBFacade{err: errors.New(secret)}
	s := NewServer(mlbFacade, nil)

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("date")
	c.SetParamValues("2025-03-04")

	err := s.PrintBaseballGames(c)
	var he *echo.HTTPError
	if !errors.As(err, &he) {
		t.Fatalf("error = %v, want *echo.HTTPError", err)
	}
	if he.Code != http.StatusInternalServerError {
		t.Fatalf("HTTPError code = %d, want %d", he.Code, http.StatusInternalServerError)
	}
	if he.Internal == nil {
		t.Fatal("HTTPError Internal is nil; underlying error should be preserved for logging")
	}

	// Through Echo's error handler the response must not leak the underlying error.
	e2 := newTestEcho(&fakeMLBFacade{err: errors.New(secret)}, nil)
	rec2 := httptest.NewRecorder()
	e2.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil))
	if rec2.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec2.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec2.Body.String(), secret) {
		t.Errorf("response leaked internal error: %s", rec2.Body.String())
	}
}

func TestPrintFootballGames_ValidDate(t *testing.T) {
	nflFacade := &fakeNFLFacade{}
	e := newTestEcho(nil, nflFacade)

	req := httptest.NewRequest(http.MethodGet, "/nfl/2025-03-04", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !nflFacade.called {
		t.Fatal("NFL facade was not called")
	}
	if got := nflFacade.got.Format("2006-01-02"); got != "2025-03-04" {
		t.Fatalf("requested date = %s, want 2025-03-04", got)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/plain") {
		t.Errorf("Content-Type = %q, want text/plain", got)
	}
	if !strings.Contains(rec.Body.String(), "Mar 04 2025") {
		t.Errorf("body = %q, want it to include the formatted date", rec.Body.String())
	}
}

func TestPrintFootballGames_InternalError(t *testing.T) {
	secret := "secret nfl failure"
	nflFacade := &fakeNFLFacade{err: errors.New(secret)}
	s := NewServer(nil, nflFacade)

	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/nfl/2025-03-04", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("date")
	c.SetParamValues("2025-03-04")

	err := s.PrintFootballGames(c)
	var he *echo.HTTPError
	if !errors.As(err, &he) {
		t.Fatalf("error = %v, want *echo.HTTPError", err)
	}
	if he.Code != http.StatusInternalServerError {
		t.Fatalf("HTTPError code = %d, want %d", he.Code, http.StatusInternalServerError)
	}
	if he.Internal == nil {
		t.Fatal("HTTPError Internal is nil; underlying error should be preserved for logging")
	}

	e2 := newTestEcho(nil, &fakeNFLFacade{err: errors.New(secret)})
	rec2 := httptest.NewRecorder()
	e2.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/nfl/2025-03-04", nil))
	if rec2.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec2.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec2.Body.String(), secret) {
		t.Errorf("response leaked internal error: %s", rec2.Body.String())
	}
}
