package scheduler

import (
	"errors"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/scraper"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
)

type fakeController struct {
	infos         []scraper.GameInfo
	errs          []error
	infoCalls     int
	updateCalls   int
	finalizeCalls int
}

func (f *fakeController) SyncSchedule() error { return nil }

func (f *fakeController) KeepScheduleSynchronized(_ <-chan bool, _ time.Duration) {}

func (f *fakeController) GetGamesBetweenDates(_ time.Time, _ time.Time) ([]repository.Game, error) {
	return nil, nil
}

func (f *fakeController) GetGameInfo(_ string) (scraper.GameInfo, error) {
	idx := f.infoCalls
	f.infoCalls++
	if idx < len(f.errs) && f.errs[idx] != nil {
		return scraper.GameInfo{}, f.errs[idx]
	}
	if idx < len(f.infos) {
		return f.infos[idx], nil
	}
	return scraper.GameInfo{Status: scraper.Status{Desc: "Final"}}, nil
}

func (f *fakeController) UpdateGame(_ scraper.GameInfo) {
	f.updateCalls++
}

func (f *fakeController) FinalizeGame(_ scraper.GameInfo) {
	f.finalizeCalls++
}

func TestScheduler_GetGameInfoErrorSkipsProcessing(t *testing.T) {
	fake := &fakeController{
		errs: []error{errors.New("boom"), nil},
		infos: []scraper.GameInfo{
			{},
			{Status: scraper.Status{Desc: "Final"}},
		},
	}
	s := New(zerolog.Nop(), fake)
	s.errorBackoff = time.Millisecond
	game := repository.Game{ID: "game-1"}
	s.AddGame(game)

	start := time.Now()
	s.GetGameInfo(game)
	elapsed := time.Since(start)

	assert.Equal(t, 2, fake.infoCalls)
	assert.Equal(t, 0, fake.updateCalls)
	assert.Equal(t, 1, fake.finalizeCalls)
	assert.False(t, s.IsGameInList("game-1"))
	assert.GreaterOrEqual(t, elapsed, time.Millisecond)
}

func TestCapScheduledSleep(t *testing.T) {
	testCases := map[string]struct {
		input time.Duration
		want  time.Duration
	}{
		"negative duration is clamped up": {input: -time.Hour, want: minimumScheduledSleep},
		"zero duration is clamped up":     {input: 0, want: minimumScheduledSleep},
		"normal duration is preserved":    {input: 30 * time.Second, want: 30 * time.Second},
		"long duration is capped":         {input: 6 * time.Hour, want: maxScheduledSleep},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, capScheduledSleep(tc.input))
		})
	}
}
