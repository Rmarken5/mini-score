package general

import (
	"testing"
	"time"
)

func TestStartTime(t *testing.T) {
	originalLocal := time.Local
	t.Cleanup(func() { time.Local = originalLocal })
	// The result must not depend on time.Local.
	time.Local = time.FixedZone("Elsewhere", 9*60*60)

	testCases := map[string]struct {
		input time.Time
		want  time.Time
	}{
		"tuesday": {
			input: time.Date(2025, time.March, 4, 12, 0, 0, 0, time.UTC),
			// Tuesday 00:00 EST
			want: time.Date(2025, time.March, 4, 5, 0, 0, 0, time.UTC),
		},
		"monday": {
			input: time.Date(2025, time.March, 10, 12, 0, 0, 0, time.UTC),
			// Previous Tuesday 00:00 EST
			want: time.Date(2025, time.March, 4, 5, 0, 0, 0, time.UTC),
		},
		"weekend": {
			input: time.Date(2025, time.February, 23, 12, 0, 0, 0, time.UTC),
			// Tuesday 00:00 EST
			want: time.Date(2025, time.February, 18, 5, 0, 0, 0, time.UTC),
		},
		"dst spring forward": {
			input: time.Date(2025, time.March, 9, 12, 0, 0, 0, time.UTC),
			// Tuesday 00:00 EST, before the DST change
			want: time.Date(2025, time.March, 4, 5, 0, 0, 0, time.UTC),
		},
		"dst fall back": {
			input: time.Date(2025, time.November, 2, 12, 0, 0, 0, time.UTC),
			// Tuesday 00:00 EDT, before the DST change
			want: time.Date(2025, time.October, 28, 4, 0, 0, 0, time.UTC),
		},
		"tuesday after spring forward": {
			input: time.Date(2025, time.March, 11, 12, 0, 0, 0, time.UTC),
			// Tuesday 00:00 EDT
			want: time.Date(2025, time.March, 11, 4, 0, 0, 0, time.UTC),
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			got := StartTime(tc.input)
			if !got.Equal(tc.want) {
				t.Fatalf("StartTime(%s) = %s, want %s", tc.input, got.Format(time.RFC3339), tc.want.Format(time.RFC3339))
			}
			if got.Location() != time.UTC {
				t.Fatalf("StartTime(%s) location = %s, want UTC", tc.input, got.Location())
			}
		})
	}
}

func TestEndTime(t *testing.T) {
	originalLocal := time.Local
	t.Cleanup(func() { time.Local = originalLocal })
	// The result must not depend on time.Local.
	time.Local = time.FixedZone("Elsewhere", -7*60*60)

	testCases := map[string]struct {
		input time.Time
		want  time.Time
	}{
		"tuesday": {
			input: time.Date(2025, time.March, 4, 12, 0, 0, 0, time.UTC),
			// Monday 23:59:59 EDT (week crosses DST spring forward)
			want: time.Date(2025, time.March, 11, 3, 59, 59, 0, time.UTC),
		},
		"monday": {
			input: time.Date(2025, time.March, 10, 12, 0, 0, 0, time.UTC),
			// Same Monday 23:59:59 EDT
			want: time.Date(2025, time.March, 11, 3, 59, 59, 0, time.UTC),
		},
		"sunday": {
			input: time.Date(2025, time.March, 9, 12, 0, 0, 0, time.UTC),
			want:  time.Date(2025, time.March, 11, 3, 59, 59, 0, time.UTC),
		},
		"weekend": {
			input: time.Date(2025, time.February, 23, 12, 0, 0, 0, time.UTC),
			// Monday 23:59:59 EST
			want: time.Date(2025, time.February, 25, 4, 59, 59, 0, time.UTC),
		},
		"dst fall back": {
			input: time.Date(2025, time.November, 2, 12, 0, 0, 0, time.UTC),
			// Monday 23:59:59 EST, after the DST change
			want: time.Date(2025, time.November, 4, 4, 59, 59, 0, time.UTC),
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			got := EndTime(tc.input)
			if !got.Equal(tc.want) {
				t.Fatalf("EndTime(%s) = %s, want %s", tc.input, got.Format(time.RFC3339), tc.want.Format(time.RFC3339))
			}
			if got.Location() != time.UTC {
				t.Fatalf("EndTime(%s) location = %s, want UTC", tc.input, got.Location())
			}
		})
	}
}

func TestDSTOffsets(t *testing.T) {
	// Spring forward on 2025-03-09: the week starts in EST (-05:00) and ends in EDT (-04:00).
	start := StartTime(time.Date(2025, time.March, 9, 12, 0, 0, 0, time.UTC))
	end := EndTime(time.Date(2025, time.March, 9, 12, 0, 0, 0, time.UTC))
	if want := time.Date(2025, time.March, 4, 5, 0, 0, 0, time.UTC); !start.Equal(want) {
		t.Fatalf("spring start = %s, want %s", start, want)
	}
	if want := time.Date(2025, time.March, 11, 3, 59, 59, 0, time.UTC); !end.Equal(want) {
		t.Fatalf("spring end = %s, want %s", end, want)
	}
	if got, want := end.Sub(start), 6*24*time.Hour+22*time.Hour+59*time.Minute+59*time.Second; got != want {
		t.Fatalf("spring window duration = %s, want %s", got, want)
	}

	// Fall back on 2025-11-02: the week starts in EDT (-04:00) and ends in EST (-05:00).
	start = StartTime(time.Date(2025, time.November, 2, 12, 0, 0, 0, time.UTC))
	end = EndTime(time.Date(2025, time.November, 2, 12, 0, 0, 0, time.UTC))
	if want := time.Date(2025, time.October, 28, 4, 0, 0, 0, time.UTC); !start.Equal(want) {
		t.Fatalf("fall start = %s, want %s", start, want)
	}
	if want := time.Date(2025, time.November, 4, 4, 59, 59, 0, time.UTC); !end.Equal(want) {
		t.Fatalf("fall end = %s, want %s", end, want)
	}
	if got, want := end.Sub(start), 7*24*time.Hour+59*time.Minute+59*time.Second; got != want {
		t.Fatalf("fall window duration = %s, want %s", got, want)
	}
}

func TestNextEasternMidnight(t *testing.T) {
	testCases := map[string]struct {
		input time.Time
		want  time.Time
	}{
		"afternoon before spring forward": {
			input: time.Date(2025, time.March, 8, 12, 0, 0, 0, time.UTC),
			// Midnight on March 9 in New York is still EST (-05:00).
			want: time.Date(2025, time.March, 9, 5, 0, 0, 0, time.UTC),
		},
		"evening before DST change": {
			input: time.Date(2025, time.March, 10, 3, 30, 0, 0, time.UTC),
			// Next local midnight is after the DST spring forward (EDT, -04:00).
			want: time.Date(2025, time.March, 10, 4, 0, 0, 0, time.UTC),
		},
		"fall back": {
			input: time.Date(2025, time.November, 1, 12, 0, 0, 0, time.UTC),
			// Midnight on November 2 is still EDT (-04:00).
			want: time.Date(2025, time.November, 2, 4, 0, 0, 0, time.UTC),
		},
		"just after eastern midnight": {
			input: time.Date(2025, time.January, 2, 5, 0, 0, 0, time.UTC),
			want:  time.Date(2025, time.January, 3, 5, 0, 0, 0, time.UTC),
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			got := NextEasternMidnight(tc.input)
			if !got.Equal(tc.want) {
				t.Fatalf("NextEasternMidnight(%s) = %s, want %s", tc.input, got.UTC().Format(time.RFC3339), tc.want.Format(time.RFC3339))
			}
		})
	}
}
