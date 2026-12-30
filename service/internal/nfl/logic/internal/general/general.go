package general

import (
	"time"
	_ "time/tzdata"
)

// easternLocation is the timezone used for the NFL week window regardless of
// the host's or container's local timezone.
var easternLocation = mustLoadLocation("America/New_York")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func StartTime(t time.Time) time.Time {

	// Calculate the number of days to subtract to reach the previous Tuesday
	daysToSubtract := int(t.Weekday() - time.Tuesday)
	if daysToSubtract < 0 {
		daysToSubtract += 7 // Add 7 days to move to the previous week
	}

	// Subtract the days to reach the previous Tuesday
	previousTuesday := t.AddDate(0, 0, -daysToSubtract)

	// Set the time to midnight (00:00:00) in the NFL timezone
	start := time.Date(previousTuesday.Year(), previousTuesday.Month(), previousTuesday.Day(), 0, 0, 0, 0, easternLocation)

	return start.UTC()
}

func EndTime(t time.Time) time.Time {

	// Calculate the number of days to add to reach the coming Monday
	daysToAdd := int(time.Monday - t.Weekday())
	if daysToAdd < 0 {
		daysToAdd += 7 // Add 7 days to move to the next week
	}

	// Add the days to reach the coming Monday
	comingMonday := t.AddDate(0, 0, daysToAdd)

	// Set the time to 11:59 PM in the NFL timezone
	end := time.Date(comingMonday.Year(), comingMonday.Month(), comingMonday.Day(), 23, 59, 59, 0, easternLocation)

	return end.UTC()
}

// NextEasternMidnight returns the next midnight in the NFL timezone
// (America/New_York) strictly after t.
func NextEasternMidnight(t time.Time) time.Time {
	local := t.In(easternLocation)
	next := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, easternLocation)
	return next
}
