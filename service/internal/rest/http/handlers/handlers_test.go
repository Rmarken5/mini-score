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
	agent "github.com/rmarken5/mini-score/service/internal/rest/user-agent"
	"github.com/rmarken5/mini-score/service/internal/scoreboard"
)

type fakeMLBFacade struct {
	scores string
	err    error
	called bool
	got    time.Time

	compactScores string
	compactErr    error
	compactCalled bool
	compactGot    time.Time

	board       scoreboard.Board
	boardErr    error
	boardCalled bool
	boardGot    time.Time
}

func (f *fakeMLBFacade) ProcessScores(ctx context.Context, date time.Time) (string, error) {
	f.called = true
	f.got = date
	return f.scores, f.err
}

func (f *fakeMLBFacade) ProcessScoresCompact(ctx context.Context, date time.Time) (string, error) {
	f.compactCalled = true
	f.compactGot = date
	return f.compactScores, f.compactErr
}

func (f *fakeMLBFacade) Scoreboard(ctx context.Context, date time.Time) (scoreboard.Board, error) {
	f.boardCalled = true
	f.boardGot = date
	return f.board, f.boardErr
}

type fakeNFLFacade struct {
	scores nflfacade.Scores
	err    error
	called bool
	got    time.Time

	board       scoreboard.Board
	boardErr    error
	boardCalled bool
	boardGot    time.Time
}

func (f *fakeNFLFacade) GetScoreboardForDate(date time.Time) (nflfacade.Scores, error) {
	f.called = true
	f.got = date
	return f.scores, f.err
}

func (f *fakeNFLFacade) Scoreboard(ctx context.Context, date time.Time) (scoreboard.Board, error) {
	f.boardCalled = true
	f.boardGot = date
	return f.board, f.boardErr
}

func newTestEcho(mlb mlbfacade.ScoreFacade, nfl nflfacade.ScoreboardFacade) *echo.Echo {
	e := echo.New()
	s := NewServer(mlb, nfl)
	idx := NewIndexHandler(log.New(io.Discard, "", 0))
	e.GET("/", idx.ServeHTTP)
	privacy := NewPrivacyHandler(log.New(io.Discard, "", 0))
	e.GET("/privacy", privacy.ServeHTTP)
	e.GET("/mlb/:date", s.PrintBaseballGames)
	e.GET("/mlb", s.PrintBaseballGames)
	e.GET("/nfl/:date", s.PrintFootballGames)
	e.GET("/nfl", s.PrintFootballGames)
	addV1Routes(e, s)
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
	for _, want := range []string{"Mini Score", `name="robots"`, `name="title"`, `href="/privacy"`} {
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

func TestPrivacyHandler(t *testing.T) {
	e := newTestEcho(nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/privacy", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want %q", got, "text/html; charset=utf-8")
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<title>Privacy Policy - Mini Score</title>",
		"Mini Score Privacy Policy",
		"Effective date: December 30, 2026",
		"What the app collects",
		"Network requests",
		"Sharing",
		"Data stored on your device",
		"Children",
		"Contact",
		`href="https://mini-score.markenshop.dev"`,
		`href="https://github.com/Rmarken5/mini-score/issues"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "us-east4.run.app") {
		t.Errorf("body should reference the public site mini-score.markenshop.dev, not the raw Cloud Run host:\n%s", body)
	}
	if strings.ContainsAny(body, "\u201c\u201d\u2018\u2019") {
		t.Errorf("body contains curly quotes:\n%s", body)
	}
}

func TestPrivacyHandlerCaching(t *testing.T) {
	e := newTestEcho(nil, nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/privacy", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheControlIndex {
		t.Fatalf("Cache-Control = %q, want %q", got, cacheControlIndex)
	}
	etag := rec.Header().Get("ETag")
	if !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) || len(etag) < 3 {
		t.Fatalf("ETag = %q, want quoted strong ETag", etag)
	}

	req := httptest.NewRequest(http.MethodGet, "/privacy", nil)
	req.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	e.ServeHTTP(rec304, req)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("conditional status = %d, want %d", rec304.Code, http.StatusNotModified)
	}
	if rec304.Body.Len() != 0 {
		t.Errorf("304 body = %q, want empty", rec304.Body.String())
	}
	if got := rec304.Header().Get("ETag"); got != etag {
		t.Errorf("304 ETag = %q, want %q", got, etag)
	}
	if got := rec304.Header().Get("Cache-Control"); got != cacheControlIndex {
		t.Errorf("304 Cache-Control = %q, want %q", got, cacheControlIndex)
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

func newTestEchoWithUA(mlb mlbfacade.ScoreFacade, nfl nflfacade.ScoreboardFacade) *echo.Echo {
	e := echo.New()
	e.Use(agent.HandleUserAgent)
	s := NewServer(mlb, nfl)
	e.GET("/mlb/:date", s.PrintBaseballGames)
	e.GET("/mlb", s.PrintBaseballGames)
	e.GET("/nfl/:date", s.PrintFootballGames)
	e.GET("/nfl", s.PrintFootballGames)
	addV1Routes(e, s)
	return e
}

func headerValuesJoined(h http.Header, key string) string {
	return strings.Join(h.Values(key), ", ")
}

func TestIndexHandlerCaching(t *testing.T) {
	e := newTestEcho(nil, nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheControlIndex {
		t.Fatalf("Cache-Control = %q, want %q", got, cacheControlIndex)
	}
	etag := rec.Header().Get("ETag")
	if !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) || len(etag) < 3 {
		t.Fatalf("ETag = %q, want quoted strong ETag", etag)
	}
	vary := strings.ToLower(headerValuesJoined(rec.Header(), "Vary"))
	for _, want := range []string{"accept-encoding", "user-agent"} {
		if !strings.Contains(vary, want) {
			t.Errorf("Vary = %q, want it to contain %q", vary, want)
		}
		if strings.Count(vary, want) != 1 {
			t.Errorf("Vary = %q contains %q %d times, want once", vary, want, strings.Count(vary, want))
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	e.ServeHTTP(rec304, req)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("conditional status = %d, want %d", rec304.Code, http.StatusNotModified)
	}
	if rec304.Body.Len() != 0 {
		t.Errorf("304 body = %q, want empty", rec304.Body.String())
	}
	if got := rec304.Header().Get("ETag"); got != etag {
		t.Errorf("304 ETag = %q, want %q", got, etag)
	}
	if got := rec304.Header().Get("Cache-Control"); got != cacheControlIndex {
		t.Errorf("304 Cache-Control = %q, want %q", got, cacheControlIndex)
	}
}

func TestConditionalGet(t *testing.T) {
	mlbFacade := &fakeMLBFacade{scores: "Mar, 04 2025\n"}
	e := newTestEcho(mlbFacade, nil)

	req := httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag")
	}

	testCases := []struct {
		name       string
		ifNone     string
		wantStatus int
	}{
		{name: "matching", ifNone: etag, wantStatus: http.StatusNotModified},
		{name: "weak", ifNone: "W/" + etag, wantStatus: http.StatusNotModified},
		{name: "list", ifNone: `"other", W/` + etag, wantStatus: http.StatusNotModified},
		{name: "wildcard", ifNone: "*", wantStatus: http.StatusNotModified},
		{name: "mismatched", ifNone: `"other"`, wantStatus: http.StatusOK},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil)
			req.Header.Set("If-None-Match", tc.ifNone)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if tc.wantStatus == http.StatusNotModified {
				if rec.Body.Len() != 0 {
					t.Errorf("304 body = %q, want empty", rec.Body.String())
				}
				if rec.Header().Get("ETag") != etag {
					t.Errorf("304 ETag = %q, want %q", rec.Header().Get("ETag"), etag)
				}
				if rec.Header().Get("Cache-Control") == "" {
					t.Error("304 missing Cache-Control")
				}
				if rec.Header().Get("Vary") == "" {
					t.Error("304 missing Vary")
				}
			} else if rec.Body.String() != mlbFacade.scores {
				t.Errorf("200 body = %q, want %q", rec.Body.String(), mlbFacade.scores)
			}
		})
	}
}

func TestCacheControlMLB(t *testing.T) {
	now := time.Now().UTC()
	past := now.AddDate(0, 0, -2).Format(layout)
	future := now.AddDate(0, 0, 2).Format(layout)
	today := now.Format(layout)

	testCases := []struct {
		name string
		path string
		want string
	}{
		{name: "past day immutable", path: "/mlb/" + past, want: cacheControlImmutable},
		{name: "today short", path: "/mlb/" + today, want: cacheControlShort},
		{name: "future short", path: "/mlb/" + future, want: cacheControlShort},
		{name: "no date short", path: "/mlb", want: cacheControlShort},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEcho(&fakeMLBFacade{scores: "board"}, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.want {
				t.Fatalf("Cache-Control = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCacheControlNFL(t *testing.T) {
	now := time.Now().UTC()
	past := now.AddDate(0, 0, -14).Format(layout)
	future := now.AddDate(0, 0, 14).Format(layout)
	today := now.Format(layout)

	testCases := []struct {
		name string
		path string
		want string
	}{
		{name: "past week immutable", path: "/nfl/" + past, want: cacheControlImmutable},
		{name: "today short", path: "/nfl/" + today, want: cacheControlShort},
		{name: "future week short", path: "/nfl/" + future, want: cacheControlShort},
		{name: "no date short", path: "/nfl", want: cacheControlShort},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEcho(nil, &fakeNFLFacade{})
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.want {
				t.Fatalf("Cache-Control = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestScoreResponsesHaveConsistentHeaders(t *testing.T) {
	mlbFacade := &fakeMLBFacade{scores: "board", compactScores: "compact"}
	nflFacade := &fakeNFLFacade{}
	e := newTestEchoWithUA(mlbFacade, nflFacade)

	paths := []string{
		"/mlb/2025-03-04",
		"/mlb/2025-03-04?format=compact",
		"/nfl/2025-03-04",
		"/nfl/2025-03-04?format=compact",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
			}
			if got := rec.Header().Get("Content-Type"); got != contentTypeTextPlain {
				t.Errorf("Content-Type = %q, want %q", got, contentTypeTextPlain)
			}
			if rec.Header().Get("ETag") == "" {
				t.Error("missing ETag")
			}
			if rec.Header().Get("Cache-Control") == "" {
				t.Error("missing Cache-Control")
			}
			vary := strings.ToLower(headerValuesJoined(rec.Header(), "Vary"))
			for _, want := range []string{"accept-encoding", "user-agent"} {
				if !strings.Contains(vary, want) {
					t.Errorf("Vary = %q, want it to contain %q", vary, want)
				}
				if strings.Count(vary, want) != 1 {
					t.Errorf("Vary = %q contains %q %d times, want once", vary, want, strings.Count(vary, want))
				}
			}
		})
	}
}

func TestETagVariesByLayout(t *testing.T) {
	mlbFacade := &fakeMLBFacade{scores: "same bytes"}
	e := newTestEchoWithUA(mlbFacade, nil)

	request := func(ua string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04", nil)
		req.Header.Set("User-Agent", ua)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	mobile := request("Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148")
	desktop := request("Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36")
	if mobile.Code != http.StatusOK || desktop.Code != http.StatusOK {
		t.Fatalf("statuses = %d, %d; want 200, 200", mobile.Code, desktop.Code)
	}
	if mobile.Header().Get("ETag") == desktop.Header().Get("ETag") {
		t.Errorf("ETag = %q for both layouts, want different ETags", mobile.Header().Get("ETag"))
	}
}

func TestPrintBaseballGames_CompactFormat(t *testing.T) {
	mlbFacade := &fakeMLBFacade{
		scores:        "pretty board",
		compactScores: "Mar 04 2025\nNYY@BOS 3-2 Final\n",
	}
	e := newTestEcho(mlbFacade, nil)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04?format=compact", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !mlbFacade.compactCalled {
		t.Error("compact facade was not called")
	}
	if mlbFacade.called {
		t.Error("pretty facade was called for compact request")
	}
	if got := rec.Body.String(); got != mlbFacade.compactScores {
		t.Errorf("body = %q, want %q", got, mlbFacade.compactScores)
	}

	mlbFacade.called, mlbFacade.compactCalled = false, false
	recPretty := httptest.NewRecorder()
	e.ServeHTTP(recPretty, httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04?format=pretty", nil))
	if recPretty.Code != http.StatusOK {
		t.Fatalf("pretty status = %d, want %d", recPretty.Code, http.StatusOK)
	}
	if !mlbFacade.called || mlbFacade.compactCalled {
		t.Errorf("pretty request called=(%v) compactCalled=(%v), want true, false", mlbFacade.called, mlbFacade.compactCalled)
	}
	if got := recPretty.Body.String(); got != mlbFacade.scores {
		t.Errorf("pretty body = %q, want %q", got, mlbFacade.scores)
	}
}

func TestPrintBaseballGames_CompactNotImplemented(t *testing.T) {
	e := newTestEcho(nil, nil)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/mlb/2025-03-04?format=compact", nil))
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusNotImplemented, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "compact") {
		t.Errorf("body = %q, want it to mention compact", rec.Body.String())
	}
}

func TestPrintFootballGames_CompactAndInvalidFormat(t *testing.T) {
	nflFacade := &fakeNFLFacade{}
	e := newTestEcho(nil, nflFacade)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nfl/2025-03-04?format=compact", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := rec.Body.String(); got != "Mar 04 2025\n" {
		t.Errorf("compact body = %q, want %q", got, "Mar 04 2025\n")
	}

	nflFacade.called = false
	recInvalid := httptest.NewRecorder()
	e.ServeHTTP(recInvalid, httptest.NewRequest(http.MethodGet, "/nfl/2025-03-04?format=json", nil))
	if recInvalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid format status = %d, want %d", recInvalid.Code, http.StatusBadRequest)
	}
	if !strings.Contains(recInvalid.Body.String(), "invalid format") {
		t.Errorf("invalid format body = %q, want it to mention invalid format", recInvalid.Body.String())
	}
	if nflFacade.called {
		t.Error("NFL facade was called for invalid format")
	}
}

func TestInvalidFormatReturnsBadRequest(t *testing.T) {
	mlbFacade := &fakeMLBFacade{}
	nflFacade := &fakeNFLFacade{}
	e := newTestEcho(mlbFacade, nflFacade)

	for _, route := range []string{"/mlb/2025-03-04?format=xml", "/nfl/2025-03-04?format=xml"} {
		t.Run(route, func(t *testing.T) {
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route, nil))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), "invalid format") {
				t.Errorf("body = %q, want it to mention invalid format", rec.Body.String())
			}
		})
	}
	if mlbFacade.called || mlbFacade.compactCalled {
		t.Error("MLB facade was called for an invalid format")
	}
	if nflFacade.called {
		t.Error("NFL facade was called for an invalid format")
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
