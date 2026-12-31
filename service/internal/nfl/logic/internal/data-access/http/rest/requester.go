package rest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/rs/zerolog"
)

const (
	scoreboardURL = "https://site.api.espn.com/apis/site/v2/sports/football/nfl/scoreboard"
	summaryURL    = "https://site.api.espn.com/apis/site/v2/sports/football/nfl/summary?event="
)

//go:generate mockgen -destination ./schedule_requestor_mock.go -package rest . Requester
type (
	Requester interface {
		GetScoreboard() (ScoreboardResponse, error)
		GetScoreboardContext(ctx context.Context) (ScoreboardResponse, error)
		GetScoreboardForDateContext(ctx context.Context, date string) (ScoreboardResponse, error)
		GetGameSummary(ctx context.Context, eventID string) (SummaryResponse, error)
	}
	RequesterImpl struct {
		logger     zerolog.Logger
		httpClient *http.Client
	}
)

func NewRequester(logger zerolog.Logger, httpClient *http.Client) *RequesterImpl {
	l := logger.With().Str("service", "requester").Logger()
	return &RequesterImpl{
		logger:     l,
		httpClient: httpClient,
	}
}

func (r *RequesterImpl) GetScoreboard() (ScoreboardResponse, error) {
	return r.GetScoreboardContext(context.Background())
}

func (r *RequesterImpl) GetScoreboardContext(ctx context.Context) (ScoreboardResponse, error) {
	var scoreboardResp ScoreboardResponse
	if err := r.getJSON(ctx, "GetScoreboard", scoreboardURL, &scoreboardResp); err != nil {
		return ScoreboardResponse{}, err
	}
	return scoreboardResp, nil
}

// GetScoreboardForDateContext fetches the ESPN scoreboard for a single date in
// YYYYMMDD format. The ESPN date-range form returns HTTP 400, so callers must
// query one date at a time.
func (r *RequesterImpl) GetScoreboardForDateContext(ctx context.Context, date string) (ScoreboardResponse, error) {
	date = strings.TrimSpace(date)
	if date == "" {
		return ScoreboardResponse{}, fmt.Errorf("date is required")
	}
	var scoreboardResp ScoreboardResponse
	target := scoreboardURL + "?dates=" + url.QueryEscape(date)
	if err := r.getJSON(ctx, "GetScoreboardForDate", target, &scoreboardResp); err != nil {
		return ScoreboardResponse{}, err
	}
	return scoreboardResp, nil
}

func (r *RequesterImpl) GetGameSummary(ctx context.Context, eventID string) (SummaryResponse, error) {
	var summaryResp SummaryResponse
	if eventID == "" {
		return SummaryResponse{}, fmt.Errorf("event id is required")
	}
	target := summaryURL + url.QueryEscape(eventID)
	if err := r.getJSON(ctx, "GetGameSummary", target, &summaryResp); err != nil {
		return SummaryResponse{}, err
	}
	return summaryResp, nil
}

func (r *RequesterImpl) getJSON(ctx context.Context, method, target string, dest any) error {
	logger := r.logger.With().Str("method", method).Logger()
	logger.Debug().Str("url", target).Msg("requesting ESPN API")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		logger.Error().Err(err).Str("url", target).Msg("unable to create request")
		return fmt.Errorf("unable to create request for %s: %w", target, err)
	}

	resp, err := r.httpClient.Do(req)
	if err != nil {
		logger.Error().Err(err).Str("url", target).Msg("request failed")
		return fmt.Errorf("unable to request %s: %w", target, err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			logger.Error().Err(err).Msg("While closing response body")
		}
	}()

	if resp.StatusCode != http.StatusOK {
		logger.Error().Int("status", resp.StatusCode).Str("url", target).Msg("unexpected response status")
		return fmt.Errorf("cannot continue. response code: %d", resp.StatusCode)
	}

	if err := json.NewDecoder(resp.Body).Decode(dest); err != nil {
		logger.Error().Err(err).Msg("while decoding response")
		return fmt.Errorf("while decoding response from %s: %w", target, err)
	}

	return nil
}
