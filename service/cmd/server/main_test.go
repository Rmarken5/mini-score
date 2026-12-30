package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog"
)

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
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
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
