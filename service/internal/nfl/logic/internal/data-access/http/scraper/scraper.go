package scraper

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"time"
)

const (
	cdnScheduleURL = "https://cdn.espn.com/core/nfl/schedule?xhr=1"
	cdnGameURL     = "https://cdn.espn.com/core/nfl/game?xhr=1&gameId="
)

func doGet(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			delay := time.Duration(attempt) * time.Second
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
		bytes, retry, err := doGetOnce(ctx, client, url)
		if err == nil {
			return bytes, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func doGetOnce(ctx context.Context, client *http.Client, url string) ([]byte, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, fmt.Errorf("unable to create request for %s: %w", url, err)
	}

	res, err := client.Do(req)
	if err != nil {
		return nil, true, fmt.Errorf("unable to make request for %s: %w", url, err)
	}
	defer func() { _ = res.Body.Close() }()

	bytes, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, true, fmt.Errorf("unable to read bytes from request %s: %w", url, err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, true, fmt.Errorf("unexpected status code %d from %s", res.StatusCode, url)
	}
	return bytes, false, nil
}

func (s *Scraper) fetchSchedule(ctx context.Context) (BySeasonType, error) {
	bytes, err := doGet(ctx, s.httpClient, cdnScheduleURL)
	if err != nil {
		return nil, err
	}
	return parseScheduleResponse(bytes)
}

func (s *Scraper) fetchGamesForWeek(ctx context.Context, week Week) (Games, error) {
	url := fmt.Sprintf("%s&week=%d&year=%d&seasontype=%d", cdnScheduleURL, week.WeekNumber, week.Year, week.SeasonType)
	bytes, err := doGet(ctx, s.httpClient, url)
	if err != nil {
		return nil, err
	}
	return parseWeekGamesResponse(bytes)
}

func (s *Scraper) fetchGameInfo(ctx context.Context, gameID string) (GameInfo, error) {
	bytes, err := doGet(ctx, s.httpClient, cdnGameURL+gameID)
	if err != nil {
		return GameInfo{}, err
	}
	return parseGameInfoResponse(bytes)
}

type cdnScheduleResponse struct {
	Content struct {
		Defaults struct {
			Year int `json:"year"`
		} `json:"defaults"`
		Calendar []struct {
			Value   string `json:"value"`
			Label   string `json:"label"`
			Entries []struct {
				Value          string `json:"value"`
				Label          string `json:"label"`
				AlternateLabel string `json:"alternateLabel"`
				StartDate      string `json:"startDate"`
				EndDate        string `json:"endDate"`
			} `json:"entries"`
		} `json:"calendar"`
	} `json:"content"`
}

func parseScheduleResponse(bytes []byte) (BySeasonType, error) {
	var resp cdnScheduleResponse
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, fmt.Errorf("unable to unmarshal schedule response: %w", err)
	}

	year := resp.Content.Defaults.Year
	if year == 0 {
		year = time.Now().Year()
	}

	weeks := make(BySeasonType, 0)
	for _, cal := range resp.Content.Calendar {
		seasonType, err := strconv.Atoi(cal.Value)
		if err != nil {
			continue
		}
		if SeasonType(seasonType) == 4 { // Off Season has no weeks
			continue
		}
		for _, entry := range cal.Entries {
			weekNumber, err := strconv.Atoi(entry.Value)
			if err != nil {
				continue
			}
			start, err := parseESPNDate(entry.StartDate)
			if err != nil {
				return nil, err
			}
			end, err := parseESPNDate(entry.EndDate)
			if err != nil {
				return nil, err
			}
			text := entry.AlternateLabel
			if text == "" {
				text = entry.Label
			}
			weeks = append(weeks, Week{
				Text:       text,
				Label:      entry.Label,
				StartDate:  CustomTime{Time: start},
				EndDate:    CustomTime{Time: end},
				SeasonType: SeasonType(seasonType),
				WeekNumber: weekNumber,
				Year:       year,
				URL:        fmt.Sprintf("/nfl/schedule/_/week/%d/year/%d/seasontype/%d", weekNumber, year, seasonType),
			})
		}
	}

	if len(weeks) == 0 {
		return nil, fmt.Errorf("unable to find weeks in schedule")
	}

	sort.Sort(weeks)
	return weeks, nil
}

func parseESPNDate(value string) (time.Time, error) {
	t, err := time.Parse(customTimeLayout, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("unable to parse date %q: %w", value, err)
	}
	return t.UTC(), nil
}

type cdnWeekScheduleResponse struct {
	Content struct {
		Schedule map[string]struct {
			Games []struct {
				ID     string `json:"id"`
				Date   string `json:"date"`
				Status struct {
					Type struct {
						Completed bool `json:"completed"`
					} `json:"type"`
				} `json:"status"`
				Competitions []struct {
					Competitors []struct {
						ID       string `json:"id"`
						HomeAway string `json:"homeAway"`
						Score    string `json:"score"`
						Winner   bool   `json:"winner"`
						Team     struct {
							ID               string `json:"id"`
							Abbreviation     string `json:"abbreviation"`
							DisplayName      string `json:"displayName"`
							ShortDisplayName string `json:"shortDisplayName"`
							Name             string `json:"name"`
							ShortName        string `json:"shortName"`
							Location         string `json:"location"`
						} `json:"team"`
					} `json:"competitors"`
				} `json:"competitions"`
			} `json:"games"`
		} `json:"schedule"`
	} `json:"content"`
}

func parseWeekGamesResponse(bytes []byte) (Games, error) {
	var resp cdnWeekScheduleResponse
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return nil, fmt.Errorf("unable to unmarshal week schedule response: %w", err)
	}

	games := Games{}
	for dateKey, day := range resp.Content.Schedule {
		dayGames := make([]Game, 0, len(day.Games))
		for _, g := range day.Games {
			if len(g.Competitions) == 0 {
				continue
			}
			game := Game{
				ID:        g.ID,
				Date:      g.Date,
				Completed: g.Status.Type.Completed,
			}
			for _, c := range g.Competitions[0].Competitors {
				isHome := c.HomeAway == "home"
				game.Competitors = append(game.Competitors, Competitor{
					ID:               c.ID,
					Abbrev:           c.Team.Abbreviation,
					DisplayName:      c.Team.DisplayName,
					ShortDisplayName: c.Team.ShortDisplayName,
					Name:             c.Team.Name,
					ShortName:        c.Team.ShortName,
					Location:         c.Team.Location,
					IsHome:           isHome,
				})
				game.Teams = append(game.Teams, NFLTeam{
					ID:               c.ID,
					Abbrev:           c.Team.Abbreviation,
					DisplayName:      c.Team.DisplayName,
					ShortDisplayName: c.Team.ShortDisplayName,
					Name:             c.Team.Name,
					ShortName:        c.Team.ShortName,
					Location:         c.Team.Location,
					IsHome:           isHome,
				})
			}
			dayGames = append(dayGames, game)
		}
		if len(dayGames) > 0 {
			games[dateKey] = dayGames
		}
	}
	return games, nil
}

type cdnGameResponse struct {
	GameID          int `json:"gameId"`
	GamepackageJSON struct {
		Header struct {
			ID     string `json:"id"`
			Season struct {
				Year int `json:"year"`
				Type int `json:"type"`
			} `json:"season"`
			Competitions []struct {
				Status struct {
					Type struct {
						Description string `json:"description"`
						Detail      string `json:"detail"`
						ShortDetail string `json:"shortDetail"`
						ID          string `json:"id"`
						State       string `json:"state"`
						Completed   bool   `json:"completed"`
					} `json:"type"`
				} `json:"status"`
				Competitors []struct {
					HomeAway string `json:"homeAway"`
					Score    string `json:"score"`
					Winner   bool   `json:"winner"`
					Team     struct {
						Abbreviation     string `json:"abbreviation"`
						DisplayName      string `json:"displayName"`
						ShortDisplayName string `json:"shortDisplayName"`
					} `json:"team"`
					Linescores []struct {
						DisplayValue string `json:"displayValue"`
					} `json:"linescores"`
				} `json:"competitors"`
			} `json:"competitions"`
		} `json:"header"`
	} `json:"gamepackageJSON"`
}

func parseGameInfoResponse(bytes []byte) (GameInfo, error) {
	var resp cdnGameResponse
	if err := json.Unmarshal(bytes, &resp); err != nil {
		return GameInfo{}, fmt.Errorf("unable to unmarshal game response: %w", err)
	}

	header := resp.GamepackageJSON.Header
	if len(header.Competitions) == 0 {
		return GameInfo{}, fmt.Errorf("no competitions found for game")
	}
	comp := header.Competitions[0]
	statusType := comp.Status.Type
	det := statusType.ShortDetail
	if det == "" {
		det = statusType.Detail
	}
	gameID := header.ID
	if gameID == "" && resp.GameID != 0 {
		gameID = strconv.Itoa(resp.GameID)
	}

	info := GameInfo{
		GameID:     gameID,
		SeasonType: header.Season.Type,
		Status: Status{
			Desc:  statusType.Description,
			Det:   det,
			ID:    statusType.ID,
			State: statusType.State,
		},
		StatusState: statusType.State,
	}
	for _, c := range comp.Competitors {
		linescores := make([]Linescores, 0, len(c.Linescores))
		for _, l := range c.Linescores {
			linescores = append(linescores, Linescores{DisplayValue: l.DisplayValue})
		}
		info.Tms = append(info.Tms, Tms{
			Abbrev:           c.Team.Abbreviation,
			DisplayName:      c.Team.DisplayName,
			ShortDisplayName: c.Team.ShortDisplayName,
			IsHome:           c.HomeAway == "home",
			Linescores:       linescores,
			Score:            c.Score,
			Winner:           c.Winner,
		})
	}
	return info, nil
}
