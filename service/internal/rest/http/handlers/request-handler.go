package handlers

import (
	"bytes"
	"fmt"
	"github.com/labstack/echo/v4"
	mlbfacade "github.com/rmarken5/mini-score/service/internal/mlb/facade"
	nflfacade "github.com/rmarken5/mini-score/service/internal/nfl/logic/rest"
	user_agent "github.com/rmarken5/mini-score/service/internal/rest/user-agent"
	"net/http"
	"time"
)

type (
	Server struct {
		mlbFacade mlbfacade.ScoreFacade
		nflFacade nflfacade.ScoreboardFacade
	}
)

const layout = "2006-01-02"

func NewServer(mlbFacade mlbfacade.ScoreFacade, scoreboard nflfacade.ScoreboardFacade) *Server {
	return &Server{mlbFacade: mlbFacade, nflFacade: scoreboard}
}

func parseDate(date string) (time.Time, error) {
	if date == "" {
		date = time.Now().Format(layout)
	}

	dateObj, err := time.Parse(layout, date)
	if err != nil {
		return time.Time{}, echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("invalid date %q: expected format %s", date, layout))
	}
	return dateObj, nil
}

func (s *Server) PrintBaseballGames(c echo.Context) error {
	dateObj, err := parseDate(c.Param("date"))
	if err != nil {
		return err
	}

	scores, err := mlbfacade.ProcessScores(s.mlbFacade, c.Request().Context(), dateObj)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
	}

	return c.String(http.StatusOK, scores)
}

func (s *Server) PrintFootballGames(c echo.Context) error {
	dateObj, err := parseDate(c.Param("date"))
	if err != nil {
		return err
	}

	gamesPerLine := 1
	if !user_agent.IsMobile(c.Request().Context()) {
		gamesPerLine = 3
	}

	scores, err := s.nflFacade.GetScoreboardForDate(dateObj)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
	}

	var buf bytes.Buffer
	if err := scores.PrintScoreboard(&buf, dateObj, gamesPerLine); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
	}

	return c.Blob(http.StatusOK, "text/plain; charset=utf-8", buf.Bytes())
}
