package scraper

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
)

//go:generate mockgen -destination scraper_mock.go -package scraper . ScheduleScraper
var _ ScheduleScraper = &Scraper{}

type (
	ScheduleScraper interface {
		FetchSchedule() (BySeasonType, error)
		FetchScheduleContext(ctx context.Context) (BySeasonType, error)
		FetchGamesForWeeks(weeks []Week) (Games, error)
		FetchGamesForWeeksContext(ctx context.Context, weeks []Week) (Games, error)
		FetchGamesForWeek(week Week) (Games, error)
		FetchGamesForWeekContext(ctx context.Context, week Week) (Games, error)
		FetchGameInfo(gameID string) (GameInfo, error)
		FetchGameInfoContext(ctx context.Context, gameID string) (GameInfo, error)
	}
	Scraper struct {
		httpClient *http.Client
	}
)

func New(httpClient *http.Client) *Scraper {
	return &Scraper{
		httpClient: httpClient,
	}
}

func (s *Scraper) FetchSchedule() (BySeasonType, error) {
	return s.FetchScheduleContext(context.Background())
}

func (s *Scraper) FetchScheduleContext(ctx context.Context) (BySeasonType, error) {
	return s.fetchSchedule(ctx)
}

func (s *Scraper) FetchGamesForWeeks(weeks []Week) (Games, error) {
	return s.FetchGamesForWeeksContext(context.Background(), weeks)
}

func (s *Scraper) FetchGamesForWeeksContext(ctx context.Context, weeks []Week) (Games, error) {
	games := Games{}

	for _, week := range weeks {
		gamesOfWeek, err := s.FetchGamesForWeekContext(ctx, week)
		if err != nil {
			return nil, fmt.Errorf("unable to fetch games for week %+v: %w", week, err)
		}
		for k, v := range gamesOfWeek {
			games[k] = v
		}
	}

	return games, nil
}

func (s *Scraper) FetchGamesForWeek(week Week) (Games, error) {
	return s.FetchGamesForWeekContext(context.Background(), week)
}

func (s *Scraper) FetchGamesForWeekContext(ctx context.Context, week Week) (Games, error) {
	return s.fetchGamesForWeek(ctx, week)
}

func (s *Scraper) FetchGameInfo(gameID string) (GameInfo, error) {
	return s.FetchGameInfoContext(context.Background(), gameID)
}

func (s *Scraper) FetchGameInfoContext(ctx context.Context, gameID string) (GameInfo, error) {
	return s.fetchGameInfo(ctx, gameID)
}

func findWeeksFromBytes(bytes []byte) (BySeasonType, error) {
	weekArrayRegExp := `"weeks":\s*(\[.*?\])`
	flatString := strings.Join(strings.Split(string(bytes), "\n"), "")
	regex, err := regexp.Compile(weekArrayRegExp)
	if err != nil {
		return nil, fmt.Errorf("unable to compile regex %s: %w", weekArrayRegExp, err)
	}

	var weeks BySeasonType
	matches := regex.FindAllStringSubmatch(flatString, -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf("unable to find weeks in schedule")
	}
	match := matches[len(matches)-1]
	if len(match) > 1 {
		err = json.Unmarshal([]byte(match[1]), &weeks)
		if err != nil {
			return nil, fmt.Errorf("unable to unmarshal string %s: %w", match[1], err)
		}
	}

	if len(weeks) > 27 {
		weeks = weeks[len(weeks)-27:]
	}
	sort.Sort(weeks)

	return weeks, nil
}

func findGamesFromBytes(bArr []byte) (Games, error) {
	flatString := strings.Join(strings.Split(string(bArr), "\n"), "")
	jsonStr := jsonStringFirstIndex(`"events":`, flatString)
	if jsonStr == "" {
		return nil, fmt.Errorf(`unable to find JSON object for "events": in response`)
	}

	var games Games
	err := json.Unmarshal([]byte(jsonStr), &games)
	if err != nil {
		return nil, fmt.Errorf("unable to unmarshal string %s: %w", jsonStr, err)
	}

	return games, nil
}

func findGameInfoFromBytes(bArr []byte) (GameInfo, error) {
	flatString := strings.Join(strings.Split(string(bArr), "\n"), "")
	jsonStr := jsonStringLastIndex(`"gmStrp":`, flatString)
	if jsonStr == "" {
		return GameInfo{}, fmt.Errorf(`unable to find JSON object for "gmStrp": in response`)
	}

	var gameInfo GameInfo
	err := json.Unmarshal([]byte(jsonStr), &gameInfo)
	if err != nil {
		return GameInfo{}, fmt.Errorf("unable to unmarshal string %s: %w", jsonStr, err)
	}

	return gameInfo, nil
}

func jsonStringFirstIndex(word, html string) string {
	idx := strings.Index(html, word)
	if idx == -1 {
		return ""
	}
	return extractJSONObject(html[idx+len(word):])
}

func jsonStringLastIndex(word, html string) string {
	idx := strings.LastIndex(html, word)
	if idx == -1 {
		return ""
	}
	return extractJSONObject(html[idx+len(word):])
}

// extractJSONObject returns the first balanced {...} object found in str,
// skipping any whitespace or other characters before the opening brace.
// Braces inside JSON string literals (including escaped quotes) are ignored.
// It returns an empty string if no complete balanced object is present.
func extractJSONObject(str string) string {
	start := strings.IndexByte(str, '{')
	if start == -1 {
		return ""
	}

	depth := 0
	inString := false
	escaped := false

	for i := start; i < len(str); i++ {
		c := str[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}

		switch c {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return str[start : i+1]
			}
		}
	}

	return ""
}
