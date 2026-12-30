package handlers

import (
	"testing"
	"time"
)

func TestDayResponseCacheControlUsesEasternMidnight(t *testing.T) {
	date := time.Date(2026, time.December, 30, 0, 0, 0, 0, time.UTC)
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}

	tests := []struct {
		name           string
		now            time.Time
		dateSpecified  bool
		wantCacheValue string
	}{
		{
			name:           "evening game after UTC midnight still short-lived",
			now:            time.Date(2026, time.December, 30, 20, 0, 0, 0, loc),
			dateSpecified:  true,
			wantCacheValue: cacheControlShort,
		},
		{
			name:           "one second before Eastern midnight still short-lived",
			now:            time.Date(2026, time.December, 30, 23, 59, 59, 0, loc),
			dateSpecified:  true,
			wantCacheValue: cacheControlShort,
		},
		{
			name:           "Eastern midnight makes the day immutable",
			now:            time.Date(2026, time.December, 31, 0, 0, 0, 0, loc),
			dateSpecified:  true,
			wantCacheValue: cacheControlImmutable,
		},
		{
			name:           "unspecified date always short-lived",
			now:            time.Date(2027, time.January, 2, 12, 0, 0, 0, loc),
			dateSpecified:  false,
			wantCacheValue: cacheControlShort,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := dayResponseCacheControl(date, tc.dateSpecified, tc.now); got != tc.wantCacheValue {
				t.Fatalf("dayResponseCacheControl(%s, %v) = %q, want %q", tc.now.Format(time.RFC3339), tc.dateSpecified, got, tc.wantCacheValue)
			}
		})
	}
}
