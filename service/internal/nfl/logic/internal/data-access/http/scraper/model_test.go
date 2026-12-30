package scraper

import (
	"encoding/json"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCustomTimeUnmarshalJSON(t *testing.T) {
	t.Run("valid timestamp", func(t *testing.T) {
		var ct CustomTime
		require.NoError(t, json.Unmarshal([]byte(`"2026-12-31T20:15Z"`), &ct))
		assert.Equal(t, time.Date(2026, 12, 31, 20, 15, 0, 0, time.UTC), ct.Time)
	})

	for name, input := range map[string]string{
		"zero":      `0`,
		"null":      `null`,
		"bad shape": `"not-a-date"`,
		"number":    `123`,
	} {
		t.Run(name, func(t *testing.T) {
			var ct CustomTime
			assert.Error(t, json.Unmarshal([]byte(input), &ct))
		})
	}
}

func TestBySeasonType_Len(t *testing.T) {
	weeks := BySeasonType{
		{Year: 2021, SeasonType: PreSeason, WeekNumber: 1},
		{Year: 2021, SeasonType: RegSeason, WeekNumber: 2},
		{Year: 2021, SeasonType: PostSeason, WeekNumber: 3},
	}

	assert.Equal(t, 3, weeks.Len(), "Length should be 3")
}

func TestBySeasonType_Swap(t *testing.T) {
	weeks := BySeasonType{
		{Year: 2021, SeasonType: PreSeason, WeekNumber: 2},
		{Year: 2021, SeasonType: RegSeason, WeekNumber: 1},
	}

	weeks.Swap(0, 1)

	assert.Equal(t, RegSeason, weeks[0].SeasonType, "First element should be RegSeason")
	assert.Equal(t, PreSeason, weeks[1].SeasonType, "Second element should be PreSeason")
}

func TestBySeasonType_Less(t *testing.T) {
	weeks := BySeasonType{
		{Year: 2020, SeasonType: RegSeason, WeekNumber: 3},
		{Year: 2021, SeasonType: RegSeason, WeekNumber: 3},
		{Year: 2020, SeasonType: RegSeason, WeekNumber: 3},
		{Year: 2020, SeasonType: PostSeason, WeekNumber: 3},
		{Year: 2020, SeasonType: RegSeason, WeekNumber: 3},
		{Year: 2020, SeasonType: RegSeason, WeekNumber: 4},
	}

	less := weeks.Less(0, 1)
	assert.True(t, less, "First element should be less than the second element")

	less = weeks.Less(2, 3)
	assert.True(t, less, "First element should be less than the second element")

	less = weeks.Less(4, 5)
	assert.True(t, less, "First element should be less than the second element")

}

func TestBySeasonType_Sort(t *testing.T) {
	weeks := BySeasonType{
		{Year: 2021, SeasonType: RegSeason, WeekNumber: 2},
		{Year: 2020, SeasonType: PreSeason, WeekNumber: 1},
		{Year: 2021, SeasonType: PostSeason, WeekNumber: 3},
	}

	sort.Sort(weeks)

	assert.Equal(t, PreSeason, weeks[0].SeasonType, "First element should be PreSeason")
	assert.Equal(t, RegSeason, weeks[1].SeasonType, "Second element should be RegSeason")
	assert.Equal(t, PostSeason, weeks[2].SeasonType, "Third element should be PostSeason")
}
