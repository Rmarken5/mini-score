package handlers

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	mlbfacade "github.com/rmarken5/mini-score/service/internal/mlb/facade"
	nflfacade "github.com/rmarken5/mini-score/service/internal/nfl/logic/rest"
	user_agent "github.com/rmarken5/mini-score/service/internal/rest/user-agent"
)

type (
	Server struct {
		mlbFacade mlbfacade.ScoreFacade
		nflFacade nflfacade.ScoreboardFacade
	}

	compactScoreFacade interface {
		ProcessScoresCompact(ctx context.Context, date time.Time) (string, error)
	}
)

const (
	layout = "2006-01-02"

	formatPretty  = "pretty"
	formatCompact = "compact"
)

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

func parseFormat(c echo.Context) (string, error) {
	format := c.QueryParam("format")
	switch format {
	case "", formatPretty:
		return formatPretty, nil
	case formatCompact:
		return formatCompact, nil
	default:
		return "", echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("invalid format %q: expected %q or %q", format, formatPretty, formatCompact))
	}
}

func gamesPerLineForRequest(c echo.Context) int {
	if user_agent.IsMobile(c.Request().Context()) {
		return 1
	}
	return 3
}

func (s *Server) PrintBaseballGames(c echo.Context) error {
	dateParam := c.Param("date")
	dateObj, err := parseDate(dateParam)
	if err != nil {
		return err
	}

	format, err := parseFormat(c)
	if err != nil {
		return err
	}

	var scores string
	variant := "mlb:compact"
	if format == formatCompact {
		compact, ok := s.mlbFacade.(compactScoreFacade)
		if !ok {
			return echo.NewHTTPError(http.StatusNotImplemented, "compact format is not supported")
		}
		scores, err = compact.ProcessScoresCompact(c.Request().Context(), dateObj)
	} else {
		variant = fmt.Sprintf("mlb:pretty:%d", gamesPerLineForRequest(c))
		scores, err = mlbfacade.ProcessScores(s.mlbFacade, c.Request().Context(), dateObj)
	}
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
	}

	cacheControl := mlbResponseCacheControl(dateObj, dateParam != "", time.Now())
	return writeCachedResponse(c, contentTypeTextPlain, []byte(scores), cacheControl, variant)
}

func (s *Server) PrintFootballGames(c echo.Context) error {
	dateParam := c.Param("date")
	dateObj, err := parseDate(dateParam)
	if err != nil {
		return err
	}

	format, err := parseFormat(c)
	if err != nil {
		return err
	}

	scores, err := s.nflFacade.GetScoreboardForDate(dateObj)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
	}

	var buf bytes.Buffer
	variant := ""
	if format == formatCompact {
		variant = "nfl:compact"
		if err := scores.PrintScoreboardCompact(&buf, dateObj); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
		}
	} else {
		gamesPerLine := gamesPerLineForRequest(c)
		variant = fmt.Sprintf("nfl:pretty:%d", gamesPerLine)
		if err := scores.PrintScoreboard(&buf, dateObj, gamesPerLine); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError).SetInternal(err)
		}
	}

	cacheControl := nflResponseCacheControl(dateObj, dateParam != "", time.Now())
	return writeCachedResponse(c, contentTypeTextPlain, buf.Bytes(), cacheControl, variant)
}
