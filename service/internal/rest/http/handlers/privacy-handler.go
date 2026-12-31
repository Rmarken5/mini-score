package handlers

import (
	"bytes"
	"embed"
	"html/template"
	"log"
	"net/http"

	"github.com/labstack/echo/v4"
)

//go:embed templates/privacy.gotmpl
var privacyFiles embed.FS

var privacyTemplate = template.Must(template.ParseFS(privacyFiles, "templates/privacy.gotmpl"))

type (
	// PrivacyHandler serves the public privacy policy page linked from the app
	// website and the Google Play listing.
	PrivacyHandler struct {
		logger *log.Logger
	}
)

func NewPrivacyHandler(logger *log.Logger) *PrivacyHandler {
	return &PrivacyHandler{logger: logger}
}

func (h *PrivacyHandler) ServeHTTP(c echo.Context) error {
	var buf bytes.Buffer
	if err := privacyTemplate.Execute(&buf, nil); err != nil {
		if h.logger != nil {
			h.logger.Printf("error rendering privacy template: %s", err)
		}
		return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
	}

	return writeCachedResponse(c, "text/html; charset=utf-8", buf.Bytes(), cacheControlIndex, "privacy")
}
