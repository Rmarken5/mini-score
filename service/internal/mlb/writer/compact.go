package writer

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
)

var compactEasternLocation = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("EST", -5*60*60)
	}
	return loc
}()

// WriteCompact renders a compact, single-line-per-game scoreboard. The first
// line is the date; each following line has the form
// "AWAY@HOME awayRuns-homeRuns Status", sorted by game start time.
func WriteCompact(scores []*fetcher.FetchScoreResponse, date time.Time) (string, error) {
	sorted := make([]*fetcher.FetchScoreResponse, 0, len(scores))
	for _, score := range scores {
		if score != nil {
			sorted = append(sorted, score)
		}
	}
	sort.Sort(fetcher.ByGameTime(sorted))

	lines := make([]string, 0, len(sorted)+1)
	lines = append(lines, date.Format(layout))
	for _, score := range sorted {
		lines = append(lines, compactGameLine(score))
	}

	return strings.Join(lines, "\n") + "\n", nil
}

func compactGameLine(score *fetcher.FetchScoreResponse) string {
	away := score.GameData.Teams.Away
	home := score.GameData.Teams.Home
	awayAbbr := away.Abbreviation
	if awayAbbr == "" {
		awayAbbr = away.TeamName
	}
	homeAbbr := home.Abbreviation
	if homeAbbr == "" {
		homeAbbr = home.TeamName
	}

	return fmt.Sprintf("%s@%s %d-%d %s",
		awayAbbr,
		homeAbbr,
		score.LiveData.Linescore.Teams.Away.Runs,
		score.LiveData.Linescore.Teams.Home.Runs,
		compactStatus(score),
	)
}

func compactStatus(score *fetcher.FetchScoreResponse) string {
	if score.GameData.Status.StatusCode == "F" {
		return "Final"
	}

	half := compactInningHalf(score.LiveData.Linescore.InningHalf)
	ordinal := strings.TrimSpace(score.LiveData.Linescore.CurrentInningOrdinal)
	if ordinal == "" && score.LiveData.Linescore.CurrentInning > 0 {
		ordinal = fmt.Sprintf("%d", score.LiveData.Linescore.CurrentInning)
	}
	if half != "" && ordinal != "" {
		return half + " " + ordinal
	}

	start := strings.TrimSpace(score.GameData.DateTime.Time)
	ampm := strings.TrimSpace(score.GameData.DateTime.AMPM)
	if start != "" && ampm != "" {
		return start + " " + ampm
	}
	if !score.GameData.DateTime.DateTime.IsZero() {
		return score.GameData.DateTime.DateTime.In(compactEasternLocation).Format("3:04 PM")
	}
	if start != "" {
		return start
	}
	return "TBD"
}

func compactInningHalf(half string) string {
	switch strings.ToLower(strings.TrimSpace(half)) {
	case "top":
		return "Top"
	case "bottom", "bot":
		return "Bot"
	case "middle", "mid":
		return "Mid"
	case "end":
		return "End"
	default:
		return strings.TrimSpace(half)
	}
}
