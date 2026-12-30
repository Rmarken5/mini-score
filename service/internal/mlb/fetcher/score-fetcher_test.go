package fetcher

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

//go:embed test-data/game.json
var gameResp []byte

//go:embed test-data/scores.json
var scoresResp []byte

func TestFetcher_FetchGames(t *testing.T) {
	testCases := map[string]struct {
		mockHttpClient   func() *httptest.Server
		expectedResponse []Game
	}{
		"should marshal games to model": {
			mockHttpClient: func() *httptest.Server {
				mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					// Define the mocks response
					response := gameResp

					// Set the response status code and content type
					w.WriteHeader(http.StatusOK)
					w.Header().Set("Content-Type", "application/json")

					// Write the response body
					_, err := w.Write(response)
					assert.NoError(t, err)

				}))
				return mockServer
			},
			expectedResponse: []Game{
				{
					GamePk: 717649,
					Link:   "/api/v1.1/game/717649/feed/live",
				}, {
					GamePk: 717647,
					Link:   "/api/v1.1/game/717647/feed/live",
				},
			},
		},
	}

	for name, tc := range testCases {
		name := name
		tc := tc
		t.Run(name, func(t *testing.T) {
			s := tc.mockHttpClient()

			fetcher := Fetcher{s.URL, s.Client()}
			games, err := FetchGame(context.Background(), &fetcher, time.Now())

			assert.NoError(t, err)
			assert.EqualValues(t, tc.expectedResponse, games)
		})
	}

}

func TestFetcher_FetchScore(t *testing.T) {

	testCases := map[string]struct {
		mockHttpClient   func() *httptest.Server
		expectedResponse FetchScoreResponse
	}{
		"should return linescore from the game": {
			mockHttpClient: func() *httptest.Server {
				mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					// Define the mocks response
					response := scoresResp

					// Set the response status code and content type
					w.WriteHeader(http.StatusOK)
					w.Header().Set("Content-Type", "application/json")

					// Write the response body
					_, err := w.Write(response)
					assert.NoError(t, err)

				}))
				return mockServer
			},
			expectedResponse: FetchScoreResponse{
				LiveData: LiveData{
					Linescore: Linescore{
						CurrentInning:        9,
						CurrentInningOrdinal: "9th",
						InningState:          "Bottom",
						InningHalf:           "Bottom",
						IsTopInning:          false,
						ScheduledInnings:     9,
						Teams: TeamStats{
							Home: TeamStat{
								Runs:       3,
								Hits:       9,
								Errors:     2,
								LeftOnBase: 6,
							},
							Away: TeamStat{
								Runs:       5,
								Hits:       9,
								Errors:     0,
								LeftOnBase: 6,
							},
						},
						Balls:   3,
						Strikes: 2,
						Outs:    3,
						Innings: []Inning{
							{
								Num:        1,
								OrdinalNum: "1st",
								Home: Home{
									Runs:       0,
									Hits:       0,
									Errors:     1,
									LeftOnBase: 0,
								},
								Away: Away{
									Runs:       1,
									Hits:       2,
									Errors:     0,
									LeftOnBase: 1,
								},
							},
							{
								Num:        2,
								OrdinalNum: "2nd",
								Home: Home{
									Runs:       0,
									Hits:       2,
									Errors:     0,
									LeftOnBase: 2,
								},
								Away: Away{
									Runs:       0,
									Hits:       0,
									Errors:     0,
									LeftOnBase: 0,
								},
							},
							{
								Num:        3,
								OrdinalNum: "3rd",
								Home: Home{
									Runs:       1,
									Hits:       1,
									Errors:     0,
									LeftOnBase: 1,
								},
								Away: Away{
									Runs:       0,
									Hits:       0,
									Errors:     0,
									LeftOnBase: 0,
								},
							},
							{
								Num:        4,
								OrdinalNum: "4th",
								Home: Home{
									Runs:       0,
									Hits:       2,
									Errors:     0,
									LeftOnBase: 2,
								},
								Away: Away{
									Runs:       1,
									Hits:       2,
									Errors:     0,
									LeftOnBase: 1,
								},
							},
							{
								Num:        5,
								OrdinalNum: "5th",
								Home: Home{
									Runs:       0,
									Hits:       1,
									Errors:     0,
									LeftOnBase: 0,
								},
								Away: Away{
									Runs:       0,
									Hits:       1,
									Errors:     0,
									LeftOnBase: 1,
								},
							},
							{
								Num:        6,
								OrdinalNum: "6th",
								Home: Home{
									Runs:       0,
									Hits:       0,
									Errors:     0,
									LeftOnBase: 0,
								},
								Away: Away{
									Runs:       0,
									Hits:       0,
									Errors:     0,
									LeftOnBase: 1,
								},
							},
							{
								Num:        7,
								OrdinalNum: "7th",
								Home: Home{
									Runs:       0,
									Hits:       1,
									Errors:     1,
									LeftOnBase: 1,
								},
								Away: Away{
									Runs:       3,
									Hits:       1,
									Errors:     0,
									LeftOnBase: 0,
								},
							},
							{
								Num:        8,
								OrdinalNum: "8th",
								Home: Home{
									Runs:       0,
									Hits:       0,
									Errors:     0,
									LeftOnBase: 0,
								},
								Away: Away{
									Runs:       0,
									Hits:       1,
									Errors:     0,
									LeftOnBase: 1,
								},
							},
							{
								Num:        9,
								OrdinalNum: "9th",
								Home: Home{
									Runs:       2,
									Hits:       2,
									Errors:     0,
									LeftOnBase: 0,
								},
								Away: Away{
									Runs:       0,
									Hits:       2,
									Errors:     0,
									LeftOnBase: 1,
								},
							},
						},
					},
				},
				GameData: GameData{
					Status: GameStatus{
						AbstractGameState: "Final",
						CodedGameState:    "F",
						DetailedState:     "Final",
						StatusCode:        "F",
						StartTimeTBD:      false,
						AbstractGameCode:  "F",
					},
					Teams: Teams{
						Away: TeamData{
							Name:          "Arizona Diamondbacks",
							Abbreviation:  "AZ",
							TeamName:      "D-backs",
							ShortName:     "Arizona",
							FranchiseName: "Arizona",
							ClubName:      "Diamondbacks",
							Active:        true,
						},
						Home: TeamData{
							Name:          "Washington Nationals",
							Abbreviation:  "WSH",
							TeamName:      "Nationals",
							ShortName:     "Washington",
							FranchiseName: "Washington",
							ClubName:      "Nationals",
							Active:        true,
						},
					},

					DateTime: DateTime{
						DateTime:     time.Date(2023, 6, 22, 17, 5, 0, 0, time.UTC),
						OriginalDate: "2023-06-22",
						OfficialDate: "2023-06-22",
						DayNight:     "day",
						Time:         "1:05",
						AMPM:         "PM",
					},
				},
			},
		},
	}

	for name, tc := range testCases {
		name := name
		tc := tc
		t.Run(name, func(t *testing.T) {
			s := tc.mockHttpClient()

			fetcher := Fetcher{s.URL, s.Client()}
			score, err := FetchScore(context.Background(), &fetcher, Game{})

			assert.NoError(t, err)
			assert.EqualValues(t, tc.expectedResponse, score)

			fmt.Printf("%+v\n", score)
		})
	}
}

func TestFetcher_FetchGames_DateInRequest(t *testing.T) {
	var gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("date")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"dates":[]}`))
	}))
	defer server.Close()

	fetcher := Fetcher{server.URL, server.Client()}
	date := time.Date(2024, time.July, 4, 12, 0, 0, 0, time.UTC)
	games, err := fetcher.FetchGames(context.Background(), date)
	require.NoError(t, err)
	assert.Empty(t, games)
	assert.Equal(t, "2024-07-04", gotQuery)
}

func TestFetcher_FetchGames_Non200(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer server.Close()

	fetcher := Fetcher{server.URL, server.Client()}
	_, err := fetcher.FetchGames(context.Background(), time.Now())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}

func TestFetcher_FetchScore_Non200(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	fetcher := Fetcher{server.URL, server.Client()}
	_, err := fetcher.FetchScore(context.Background(), Game{GamePk: 123, Link: "/missing"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "404")
}

func TestFetcher_FetchGames_ContextCancellation(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		cancel()
	}()

	fetcher := Fetcher{server.URL, server.Client()}
	_, err := fetcher.FetchGames(ctx, time.Now())
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.Canceled), "expected context.Canceled, got %v", err)
}

func TestFetcher_FetchScore_ContextCancellation(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		cancel()
	}()

	fetcher := Fetcher{server.URL, server.Client()}
	_, err := fetcher.FetchScore(ctx, Game{GamePk: 1, Link: "/game"})
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.Canceled), "expected context.Canceled, got %v", err)
}

func TestFetcher_FetchScore_AlreadyCancelledContext(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	fetcher := Fetcher{server.URL, server.Client()}
	_, err := fetcher.FetchScore(ctx, Game{GamePk: 1, Link: "/game"})
	require.Error(t, err)
	assert.True(t, errors.Is(err, context.Canceled))
	assert.False(t, called)
}
