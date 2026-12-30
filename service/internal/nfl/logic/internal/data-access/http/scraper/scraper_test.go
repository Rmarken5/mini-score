package scraper

import (
	"context"
	"embed"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed test-data
var testHTML embed.FS

func Test_FindWeeksFromBytes(t *testing.T) {

	data, err := testHTML.Open("test-data/test_schedule_data.html")
	require.NoError(t, err)
	defer func() { _ = data.Close() }()

	bytes, err := io.ReadAll(data)
	require.NoError(t, err)

	evnts, err := findWeeksFromBytes(bytes)
	require.NoError(t, err)

	assert.Greater(t, len(evnts), 1)
}

func Test_FindGamesFromBytes(t *testing.T) {
	data, err := testHTML.Open("test-data/test_game_date.html")
	require.NoError(t, err)
	defer func() { _ = data.Close() }()

	bytes, err := io.ReadAll(data)
	require.NoError(t, err)

	evnts, err := findGamesFromBytes(bytes)
	require.NoError(t, err)

	assert.Len(t, evnts, 1)
}

func Test_FindGameInfoFromBytes(t *testing.T) {
	data, err := testHTML.Open("test-data/test_game_info.html")
	require.NoError(t, err)
	defer func() { _ = data.Close() }()

	bytes, err := io.ReadAll(data)
	require.NoError(t, err)

	gameInfo, err := findGameInfoFromBytes(bytes)
	require.NoError(t, err)

	assert.Equal(t, gameInfo.Tms[0].Abbrev, "CLE")
	assert.Equal(t, gameInfo.Tms[1].Abbrev, "NYJ")

}

func TestExtractJSONObject(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "object directly after key",
			in:   `{"a":1}`,
			want: `{"a":1}`,
		},
		{
			name: "leading whitespace",
			in:   " \n\t {\"a\": 1} trailing",
			want: `{"a": 1}`,
		},
		{
			name: "nested objects",
			in:   `{"a":{"b":{"c":1}},"d":2} and more`,
			want: `{"a":{"b":{"c":1}},"d":2}`,
		},
		{
			name: "closing brace inside string value",
			in:   `{"a":"} not the end","b":{"c":"}{"}} tail`,
			want: `{"a":"} not the end","b":{"c":"}{"}}`,
		},
		{
			name: "escaped quote before brace in string",
			in:   `{"a":"quote \" } still string","b":2}`,
			want: `{"a":"quote \" } still string","b":2}`,
		},
		{
			name: "missing object",
			in:   `"events": []`,
			want: "",
		},
		{
			name: "unbalanced object",
			in:   `{"a":{"b":1}`,
			want: "",
		},
		{
			name: "empty input",
			in:   "",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, extractJSONObject(tt.in))
		})
	}
}

func TestJSONStringFirstAndLastIndex(t *testing.T) {
	t.Run("space after key", func(t *testing.T) {
		html := `"events": {"a": 1}`
		assert.Equal(t, `{"a": 1}`, jsonStringFirstIndex(`"events":`, html))
		assert.Equal(t, `{"a": 1}`, jsonStringLastIndex(`"events":`, html))
	})

	t.Run("newline after key", func(t *testing.T) {
		html := "\"events\":\n  {\"a\": 1}"
		assert.Equal(t, `{"a": 1}`, jsonStringFirstIndex(`"events":`, html))
		assert.Equal(t, `{"a": 1}`, jsonStringLastIndex(`"events":`, html))
	})

	t.Run("missing key", func(t *testing.T) {
		assert.Equal(t, "", jsonStringFirstIndex(`"events":`, `"other": {"a":1}`))
		assert.Equal(t, "", jsonStringLastIndex(`"events":`, `"other": {"a":1}`))
	})

	t.Run("nested object and brace in string", func(t *testing.T) {
		html := `"gmStrp": true, "gmStrp": {"a":"}","b":{"c":1}}`
		assert.Equal(t, `{"a":"}","b":{"c":1}}`, jsonStringLastIndex(`"gmStrp":`, html))
	})

	t.Run("first vs last index", func(t *testing.T) {
		html := `"events":{"first":1} ... "events":{"second":2}`
		assert.Equal(t, `{"first":1}`, jsonStringFirstIndex(`"events":`, html))
		assert.Equal(t, `{"second":2}`, jsonStringLastIndex(`"events":`, html))
	})
}

func TestFindGamesFromBytesExtraction(t *testing.T) {
	t.Run("space after key", func(t *testing.T) {
		data := []byte(`<script>"events": {"20230803":[{"id":"1","date":"2023-08-03T00:00Z"}]}</script>`)
		games, err := findGamesFromBytes(data)
		require.NoError(t, err)
		require.Len(t, games["20230803"], 1)
		assert.Equal(t, "1", games["20230803"][0].ID)
	})

	t.Run("nested objects and brace in string", func(t *testing.T) {
		data := []byte(`"events": {"20230803":[{"id":"1","link":"http://x/{y}","teams":[{"id":"2","abbrev":"NYJ"}]}]}`)
		games, err := findGamesFromBytes(data)
		require.NoError(t, err)
		require.Len(t, games["20230803"], 1)
		assert.Equal(t, "http://x/{y}", games["20230803"][0].Link)
		require.Len(t, games["20230803"][0].Teams, 1)
		assert.Equal(t, "NYJ", games["20230803"][0].Teams[0].Abbrev)
	})

	t.Run("missing key returns error", func(t *testing.T) {
		_, err := findGamesFromBytes([]byte(`<html>no events here</html>`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "events")
	})

	t.Run("key with no object returns error", func(t *testing.T) {
		_, err := findGamesFromBytes([]byte(`"events": []`))
		require.Error(t, err)
	})

	t.Run("unbalanced object returns error", func(t *testing.T) {
		_, err := findGamesFromBytes([]byte(`"events": {"20230803":[`))
		require.Error(t, err)
	})
}

func TestFindGameInfoFromBytesExtraction(t *testing.T) {
	t.Run("space after key and brace in string", func(t *testing.T) {
		data := []byte(`"gmStrp": false, "gmStrp": { "gid": "42", "status": {"desc": "Final } ok"} }`)
		info, err := findGameInfoFromBytes(data)
		require.NoError(t, err)
		assert.Equal(t, "42", info.GameID)
		assert.Equal(t, "Final } ok", info.Status.Desc)
	})

	t.Run("missing key returns error", func(t *testing.T) {
		_, err := findGameInfoFromBytes([]byte(`<html>no game info here</html>`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "gmStrp")
	})
}

type scraperRoundTripFunc func(*http.Request) (*http.Response, error)

func (f scraperRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestScraperContextIsPassedToRequest(t *testing.T) {
	type ctxKey string
	const key ctxKey = "scraper-test"
	ctx := context.WithValue(context.Background(), key, "value")

	var saw any
	client := &http.Client{Transport: scraperRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		saw = r.Context().Value(key)
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"gameId":42,"gamepackageJSON":{"header":{"id":"42","competitions":[{"competitors":[]}]}}}`)),
		}, nil
	})}
	s := New(client)
	info, err := s.FetchGameInfoContext(ctx, "42")
	require.NoError(t, err)
	assert.Equal(t, "value", saw)
	assert.Equal(t, "42", info.GameID)
}

func TestScraperReturnsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &http.Client{Transport: scraperRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, r.Context().Err()
	})}
	s := New(client)
	_, err := s.FetchScheduleContext(ctx)
	require.ErrorIs(t, err, context.Canceled)
}

func TestScraperReturnsParseErrorAsUpstreamError(t *testing.T) {
	client := &http.Client{Transport: scraperRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"content":{}}`)),
		}, nil
	})}
	s := New(client)
	_, err := s.FetchScheduleContext(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unable to find weeks")
}

func TestParseScheduleResponse(t *testing.T) {
	body := `{"content":{"defaults":{"year":2026},"calendar":[
		{"value":"2","label":"Regular Season","entries":[
			{"value":"1","label":"Week 1","alternateLabel":"Kickoff Week","startDate":"2026-09-10T00:00Z","endDate":"2026-09-15T00:00Z"},
			{"value":"bad","label":"Ignored","startDate":"2026-09-10T00:00Z","endDate":"2026-09-15T00:00Z"}
		]},
		{"value":"4","label":"Off Season","entries":[
			{"value":"1","label":"Off","startDate":"2026-02-01T00:00Z","endDate":"2026-02-02T00:00Z"}
		]},
		{"value":"not-a-number","entries":[]}
	]}}`

	weeks, err := parseScheduleResponse([]byte(body))
	require.NoError(t, err)
	require.Len(t, weeks, 1)
	week := weeks[0]
	assert.Equal(t, "Kickoff Week", week.Text)
	assert.Equal(t, "Week 1", week.Label)
	assert.Equal(t, 2026, week.Year)
	assert.Equal(t, 1, week.WeekNumber)
	assert.Equal(t, RegSeason, week.SeasonType)
	assert.Equal(t, "/nfl/schedule/_/week/1/year/2026/seasontype/2", week.URL)
	assert.Equal(t, "2026-09-10T00:00:00Z", week.StartDate.UTC().Format("2006-01-02T15:04:05Z"))
}

func TestParseScheduleResponse_DefaultsYearAndLabel(t *testing.T) {
	body := `{"content":{"calendar":[{"value":"3","entries":[
		{"value":"1","label":"Wild Card","startDate":"2026-01-10T00:00Z","endDate":"2026-01-12T00:00Z"}
	]}]}}`
	weeks, err := parseScheduleResponse([]byte(body))
	require.NoError(t, err)
	require.Len(t, weeks, 1)
	assert.Equal(t, "Wild Card", weeks[0].Text)
	assert.NotZero(t, weeks[0].Year)
}

func TestParseScheduleResponse_Errors(t *testing.T) {
	t.Run("invalid json", func(t *testing.T) {
		_, err := parseScheduleResponse([]byte(`{`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unable to unmarshal")
	})
	t.Run("no weeks", func(t *testing.T) {
		_, err := parseScheduleResponse([]byte(`{"content":{"calendar":[{"value":"4","entries":[]}]}}`))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unable to find weeks")
	})
	t.Run("invalid start date", func(t *testing.T) {
		body := `{"content":{"calendar":[{"value":"2","entries":[{"value":"1","label":"Week 1","startDate":"nope","endDate":"2026-09-15T00:00Z"}]}]}}`
		_, err := parseScheduleResponse([]byte(body))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unable to parse date")
	})
	t.Run("invalid end date", func(t *testing.T) {
		body := `{"content":{"calendar":[{"value":"2","entries":[{"value":"1","label":"Week 1","startDate":"2026-09-10T00:00Z","endDate":"nope"}]}]}}`
		_, err := parseScheduleResponse([]byte(body))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unable to parse date")
	})
}

func TestParseWeekGamesResponse(t *testing.T) {
	body := `{"content":{"schedule":{
		"2026-09-10":{"games":[
			{"id":"401","date":"2026-09-10T00:20Z","status":{"type":{"completed":true}},"competitions":[{"competitors":[
				{"id":"1","homeAway":"home","score":"24","winner":true,"team":{"id":"21","abbreviation":"PHI","displayName":"Philadelphia Eagles","shortDisplayName":"Eagles","name":"Eagles","shortName":"PHI","location":"Philadelphia"}},
				{"id":"2","homeAway":"away","score":"17","team":{"id":"6","abbreviation":"DAL","displayName":"Dallas Cowboys","shortDisplayName":"Cowboys","name":"Cowboys","shortName":"DAL","location":"Dallas"}}
			]}]},
			{"id":"402","date":"2026-09-10T20:00Z","status":{"type":{"completed":false}},"competitions":[]}
		]},
		"2026-09-11":{"games":[{"id":"403","competitions":[]}]}
	}}}`

	games, err := parseWeekGamesResponse([]byte(body))
	require.NoError(t, err)
	require.Len(t, games, 1, "days with only empty competitions should be omitted")
	dayGames := games["2026-09-10"]
	require.Len(t, dayGames, 1)
	game := dayGames[0]
	assert.Equal(t, "401", game.ID)
	assert.Equal(t, "2026-09-10T00:20Z", game.Date)
	assert.True(t, game.Completed)
	require.Len(t, game.Competitors, 2)
	assert.Equal(t, "PHI", game.Competitors[0].Abbrev)
	assert.True(t, game.Competitors[0].IsHome)
	assert.Equal(t, "DAL", game.Competitors[1].Abbrev)
	assert.False(t, game.Competitors[1].IsHome)
	require.Len(t, game.Teams, 2)
	assert.Equal(t, "Eagles", game.Teams[0].ShortDisplayName)
	assert.Equal(t, "Dallas", game.Teams[1].Location)
}

func TestParseWeekGamesResponse_InvalidJSON(t *testing.T) {
	_, err := parseWeekGamesResponse([]byte(`not json`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unable to unmarshal week schedule")
}

func TestFetchGamesForWeekContext_SendsWeekQueryAndParses(t *testing.T) {
	var gotURL string
	body := `{"content":{"schedule":{"2026-09-10":{"games":[
		{"id":"401","date":"2026-09-10T00:20Z","status":{"type":{"completed":false}},"competitions":[{"competitors":[
			{"id":"1","homeAway":"home","team":{"abbreviation":"PHI"}},
			{"id":"2","homeAway":"away","team":{"abbreviation":"DAL"}}
		]}]}
	]}}}}`
	client := &http.Client{Transport: scraperRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotURL = r.URL.String()
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})}
	s := New(client)
	games, err := s.FetchGamesForWeekContext(context.Background(), Week{WeekNumber: 2, Year: 2026, SeasonType: RegSeason})
	require.NoError(t, err)
	require.Len(t, games["2026-09-10"], 1)
	assert.Contains(t, gotURL, "week=2")
	assert.Contains(t, gotURL, "year=2026")
	assert.Contains(t, gotURL, "seasontype=2")
	assert.Contains(t, gotURL, "cdn.espn.com/core/nfl/schedule")
}

func TestFindWeeksFromBytes_LegacyRegexHelper(t *testing.T) {
	weeks, err := findWeeksFromBytes([]byte(`prefix "weeks": [{"weekNumber":1,"label":"Week 1","seasonType":2}] suffix`))
	require.NoError(t, err)
	require.Len(t, weeks, 1)
	assert.Equal(t, "Week 1", weeks[0].Label)

	_, err = findWeeksFromBytes([]byte(`no weeks here`))
	require.Error(t, err)
}
