package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/rmarken5/mini-score/service/internal/scoreboard"
)

type scoreboardJSONFacade interface {
	Scoreboard(ctx context.Context, date time.Time) (scoreboard.Board, error)
}

func (s *Server) BaseballScoreboardJSON(c echo.Context) error {
	return s.writeScoreboardJSON(c, s.mlbFacade, "mlb:json")
}

func (s *Server) FootballScoreboardJSON(c echo.Context) error {
	return s.writeScoreboardJSON(c, s.nflFacade, "nfl:json")
}

func (s *Server) writeScoreboardJSON(c echo.Context, facade any, etagVariant string) error {
	dateParam := c.Param("date")
	dateObj, err := parseDate(dateParam)
	if err != nil {
		return err
	}

	structured, ok := facade.(scoreboardJSONFacade)
	if !ok {
		return echo.NewHTTPError(http.StatusNotImplemented, "JSON scoreboard is not supported")
	}

	board, err := structured.Scoreboard(c.Request().Context(), dateObj)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
	}
	if board.Games == nil {
		board.Games = []scoreboard.Game{}
	}

	body, err := json.Marshal(board)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
	}

	cacheControl := dayResponseCacheControl(dateObj, dateParam != "", time.Now())
	return writeCachedResponse(c, contentTypeJSON, body, cacheControl, etagVariant)
}
