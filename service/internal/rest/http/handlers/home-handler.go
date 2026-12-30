package handlers

import (
	"bytes"
	"embed"
	"github.com/labstack/echo/v4"
	"html/template"
	"log"
	"net/http"
)

//go:embed templates/index.gotmpl
var files embed.FS

var indexTemplate = template.Must(template.ParseFS(files, "templates/index.gotmpl"))

type (
	IndexHandler struct {
		logger *log.Logger
	}
)

func NewIndexHandler(logger *log.Logger) *IndexHandler {
	return &IndexHandler{logger: logger}
}

func (h *IndexHandler) ServeHTTP(c echo.Context) error {
	var buf bytes.Buffer
	if err := indexTemplate.Execute(&buf, nil); err != nil {
		if h.logger != nil {
			h.logger.Printf("error rendering index template: %s", err)
		}
		return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
	}

	return writeCachedResponse(c, "text/html; charset=utf-8", buf.Bytes(), cacheControlIndex, "index")
}
