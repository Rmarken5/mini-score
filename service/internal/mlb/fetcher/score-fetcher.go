package fetcher

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type (
	GameFetcher interface {
		FetchGames(ctx context.Context, date time.Time) ([]Game, error)
	}
	ScoreFetcher interface {
		FetchScore(ctx context.Context, game Game) (FetchScoreResponse, error)
	}

	Fetcher struct {
		apiURL     string
		httpClient *http.Client
	}
)

const (
	mlbAPIDomain = `https://statsapi.mlb.com`
	fetchGame    = `%s/api/v1/schedule?sportId=1,51&date=%s&gameTypes=E,S,R,A,F,D,L,W`
)

func NewFetcher(httpClient *http.Client) *Fetcher {
	return &Fetcher{apiURL: mlbAPIDomain, httpClient: httpClient}
}

func FetchGame(ctx context.Context, fetcher GameFetcher, date time.Time) ([]Game, error) {
	return fetcher.FetchGames(ctx, date)
}

func (f *Fetcher) FetchGames(ctx context.Context, date time.Time) ([]Game, error) {
	games := make([]Game, 0)

	dateStr := date.Format("2006-01-02")
	url := fmt.Sprintf(fetchGame, f.apiURL, dateStr)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("creating games request for %s: %w", dateStr, err)
	}

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error getting games for %s: %w", dateStr, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code fetching games for %s: %s", dateStr, resp.Status)
	}

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading games response for %s: %w", dateStr, err)
	}

	gamesModel := &FetchGamesResponse{}
	err = json.Unmarshal(respBytes, gamesModel)
	if err != nil {
		return nil, fmt.Errorf("error unmarshalling games response for %s: %w", dateStr, err)
	}

	if len(gamesModel.Dates) < 1 {
		return games, nil
	}

	for _, date := range gamesModel.Dates {
		games = append(games, date.Games...)
	}

	return games, nil
}

func FetchScore(ctx context.Context, fetcher ScoreFetcher, game Game) (FetchScoreResponse, error) {
	return fetcher.FetchScore(ctx, game)
}

func (f *Fetcher) FetchScore(ctx context.Context, game Game) (FetchScoreResponse, error) {
	url := fmt.Sprintf("%s%s", f.apiURL, game.Link)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return FetchScoreResponse{}, fmt.Errorf("creating score request for game %d: %w", game.GamePk, err)
	}

	response, err := f.httpClient.Do(req)
	if err != nil {
		return FetchScoreResponse{}, fmt.Errorf("error getting score for game %d: %w", game.GamePk, err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return FetchScoreResponse{}, fmt.Errorf("unexpected status code fetching score for game %d: %s", game.GamePk, response.Status)
	}

	responseBytes, err := io.ReadAll(response.Body)
	if err != nil {
		return FetchScoreResponse{}, fmt.Errorf("error reading score response for game %d: %w", game.GamePk, err)
	}

	responseScore := &FetchScoreResponse{}
	err = json.Unmarshal(responseBytes, responseScore)
	if err != nil {
		return FetchScoreResponse{}, fmt.Errorf("error unmarshalling score response for game %d: %w", game.GamePk, err)
	}

	return *responseScore, nil
}
