package fetcher

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ScoreboardFetcher fetches the scoreboard for an entire day in a single
// upstream request. Implementations are used by the facade when available to
// avoid an N+1 fan-out of per-game feed requests.
type ScoreboardFetcher interface {
	FetchScoreDays(ctx context.Context, date time.Time) ([]FetchScoreResponse, error)
}

const (
	fetchScoreDays  = `%s/api/v1/schedule?sportId=1,51&date=%s&gameTypes=E,S,R,A,F,D,L,W&hydrate=linescore,team`
	fetchScoreRange = `%s/api/v1/schedule?sportId=1,51&startDate=%s&endDate=%s&gameTypes=E,S,R,A,F,D,L,W&hydrate=linescore,team`
)

var easternLocation = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("EST", -5*60*60)
	}
	return loc
}()

type (
	hydratedScheduleResponse struct {
		Dates []hydratedScheduleDate `json:"dates"`
	}

	hydratedScheduleDate struct {
		Games []hydratedScheduleGame `json:"games"`
	}

	hydratedScheduleGame struct {
		GamePk       int                   `json:"gamePk"`
		GameNumber   int                   `json:"gameNumber"`
		DoubleHeader string                `json:"doubleHeader"`
		GameDate     string                `json:"gameDate"`
		OfficialDate string                `json:"officialDate"`
		Status       GameStatus            `json:"status"`
		Teams        hydratedScheduleTeams `json:"teams"`
		Linescore    *Linescore            `json:"linescore"`
	}

	hydratedScheduleTeams struct {
		Away hydratedScheduleTeam `json:"away"`
		Home hydratedScheduleTeam `json:"home"`
	}

	hydratedScheduleTeam struct {
		Team  TeamData `json:"team"`
		Score int      `json:"score"`
	}
)

// FetchScoreDays retrieves the hydrated schedule for date in a single request
// and maps each game into the FetchScoreResponse model used by the writer.
// Games with missing or malformed required fields are skipped individually.
func (f *Fetcher) FetchScoreDays(ctx context.Context, date time.Time) ([]FetchScoreResponse, error) {
	dateStr := date.Format("2006-01-02")
	url := fmt.Sprintf(fetchScoreDays, f.apiURL, dateStr)
	return f.fetchScoreboard(ctx, url, dateStr)
}

// FetchScoreRange retrieves the hydrated schedule for all games between start
// and end (inclusive dates, formatted as YYYY-MM-DD) in a single request.
func (f *Fetcher) FetchScoreRange(ctx context.Context, start, end time.Time) ([]FetchScoreResponse, error) {
	startStr := start.Format("2006-01-02")
	endStr := end.Format("2006-01-02")
	url := fmt.Sprintf(fetchScoreRange, f.apiURL, startStr, endStr)
	return f.fetchScoreboard(ctx, url, startStr+".."+endStr)
}

func (f *Fetcher) fetchScoreboard(ctx context.Context, url, label string) ([]FetchScoreResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("creating scoreboard request for %s: %w", label, err)
	}

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error getting scoreboard for %s: %w", label, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code fetching scoreboard for %s: %s", label, resp.Status)
	}

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading scoreboard response for %s: %w", label, err)
	}

	return parseHydratedSchedule(respBytes, label)
}

func parseHydratedSchedule(respBytes []byte, label string) ([]FetchScoreResponse, error) {
	schedule := &hydratedScheduleResponse{}
	if err := json.Unmarshal(respBytes, schedule); err != nil {
		return nil, fmt.Errorf("error unmarshalling scoreboard response for %s: %w", label, err)
	}

	results := make([]FetchScoreResponse, 0)
	seen := make(map[int]struct{})
	for _, d := range schedule.Dates {
		for _, game := range d.Games {
			// Doubleheaders share a date but have distinct gamePk values, so
			// dedupe only on gamePk and keep every distinct game returned.
			if _, ok := seen[game.GamePk]; ok {
				continue
			}
			mapped, ok := mapHydratedGame(game)
			if !ok {
				continue
			}
			seen[game.GamePk] = struct{}{}
			results = append(results, mapped)
		}
	}

	return results, nil
}

func mapHydratedGame(game hydratedScheduleGame) (FetchScoreResponse, bool) {
	if game.GamePk <= 0 {
		return FetchScoreResponse{}, false
	}
	if game.Teams.Away.Team.Abbreviation == "" || game.Teams.Home.Team.Abbreviation == "" {
		return FetchScoreResponse{}, false
	}
	if game.Status.StatusCode == "" {
		return FetchScoreResponse{}, false
	}
	if game.GameDate == "" {
		return FetchScoreResponse{}, false
	}
	gameTime, err := time.Parse(time.RFC3339, game.GameDate)
	if err != nil {
		return FetchScoreResponse{}, false
	}

	local := gameTime.In(easternLocation)

	var linescore Linescore
	if game.Linescore != nil {
		linescore = *game.Linescore
	}
	if linescore.Teams.Away.Runs == 0 && linescore.Teams.Home.Runs == 0 {
		if game.Teams.Away.Score != 0 || game.Teams.Home.Score != 0 {
			linescore.Teams.Away.Runs = game.Teams.Away.Score
			linescore.Teams.Home.Runs = game.Teams.Home.Score
		}
	}

	officialDate := game.OfficialDate
	if officialDate == "" {
		officialDate = local.Format("2006-01-02")
	}

	return FetchScoreResponse{
		GamePk: game.GamePk,
		LiveData: LiveData{
			Linescore: linescore,
		},
		GameData: GameData{
			Status: game.Status,
			Teams: Teams{
				Away: game.Teams.Away.Team,
				Home: game.Teams.Home.Team,
			},
			DateTime: DateTime{
				DateTime:     gameTime,
				OriginalDate: officialDate,
				OfficialDate: officialDate,
				Time:         local.Format("3:04"),
				AMPM:         local.Format("PM"),
			},
		},
	}, true
}
