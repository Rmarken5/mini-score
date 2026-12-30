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
