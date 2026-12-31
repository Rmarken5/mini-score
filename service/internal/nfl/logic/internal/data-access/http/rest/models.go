package rest

type Event struct {
	ID     string `json:"id"`
	UID    string `json:"uid"`
	Date   string `json:"date"`
	Status struct {
		Period       int     `json:"period"`
		DisplayClock string  `json:"displayClock"`
		Clock        float64 `json:"clock"`
		Type         struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			ID          string `json:"id"`
			State       string `json:"state"`
			Completed   bool   `json:"completed"`
			Detail      string `json:"detail"`
			ShortDetail string `json:"shortDetail"`
		} `json:"type"`
	} `json:"status"`
	Competitions []Competition `json:"competitions"`
}

type Competition struct {
	Competitors []Competitor `json:"competitors"`
}

type Competitor struct {
	HomeAway string `json:"homeAway"`
	Score    string `json:"score"`
	Winner   bool   `json:"winner"`
	Team     struct {
		Abbreviation     string `json:"abbreviation"`
		DisplayName      string `json:"displayName"`
		ShortDisplayName string `json:"shortDisplayName"`
	} `json:"team"`
	Linescores []Linescore `json:"linescores,omitempty"`
}

// Linescore is a single period score entry on a scoreboard competitor.
type Linescore struct {
	DisplayValue string  `json:"displayValue"`
	Value        float64 `json:"value"`
	Period       int     `json:"period"`
}

type Content struct {
	SBData struct {
		Events []Event `json:"events"`
	} `json:"sbData"`
}

// ScoreboardResponse supports both the lightweight site API scoreboard
// (top-level events) and the legacy CDN scoreboard response (content.sbData.events)
// so existing callers and tests keep working.
type ScoreboardResponse struct {
	Events  []Event `json:"events"`
	Content Content `json:"content"`
}

// AllEvents returns events from either scoreboard response shape.
func (s ScoreboardResponse) AllEvents() []Event {
	if len(s.Events) > 0 {
		return s.Events
	}
	return s.Content.SBData.Events
}

// SummaryResponse is the subset of the ESPN game summary endpoint needed for
// quarter-by-quarter linescores.
type SummaryResponse struct {
	Header struct {
		Competitions []struct {
			Competitors []struct {
				HomeAway string `json:"homeAway"`
				Score    string `json:"score"`
				Team     struct {
					Abbreviation string `json:"abbreviation"`
				} `json:"team"`
				Linescores []struct {
					DisplayValue string `json:"displayValue"`
				} `json:"linescores"`
			} `json:"competitors"`
		} `json:"competitions"`
	} `json:"header"`
}
