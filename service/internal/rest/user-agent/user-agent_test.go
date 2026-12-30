package user_agent

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

func TestHandleUserAgent_SetsMobileFlag(t *testing.T) {
	testCases := map[string]struct {
		userAgent string
		want      bool
	}{
		"iphone": {
			userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1",
			want:      true,
		},
		"desktop chrome": {
			userAgent: "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			want:      false,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			e := echo.New()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("User-Agent", tc.userAgent)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)

			var got bool
			called := false
			handler := HandleUserAgent(func(c echo.Context) error {
				called = true
				got = IsMobile(c.Request().Context())
				return nil
			})

			if err := handler(c); err != nil {
				t.Fatalf("middleware returned error: %v", err)
			}
			if !called {
				t.Fatal("next handler was not called")
			}
			if got != tc.want {
				t.Fatalf("IsMobile() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHandleUserAgent_PropagatesError(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	sentinel := errors.New("handler failed")
	handler := HandleUserAgent(func(c echo.Context) error {
		return sentinel
	})

	err := handler(c)
	if !errors.Is(err, sentinel) {
		t.Fatalf("middleware error = %v, want %v", err, sentinel)
	}
}

func TestIsMobile_DefaultsToMobileWithoutContextValue(t *testing.T) {
	if !IsMobile(context.Background()) {
		t.Fatal("IsMobile() = false, want true when context value is missing")
	}
}
