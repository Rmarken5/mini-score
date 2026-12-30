package scheduler

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/scraper"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeController struct {
	mu        sync.Mutex
	syncCalls int
	syncErr   error
	syncErrs  []error
	pollCalls int
	pollErr   error
	pollHook  func(context.Context)
}

func (f *fakeController) SyncSchedule() error { return nil }

func (f *fakeController) SyncScheduleContext(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.syncCalls++
	if len(f.syncErrs) > 0 {
		err := f.syncErrs[0]
		f.syncErrs = f.syncErrs[1:]
		return err
	}
	return f.syncErr
}

func (f *fakeController) KeepScheduleSynchronized(_ <-chan bool, _ time.Duration) {}

func (f *fakeController) KeepScheduleSynchronizedContext(_ context.Context, _ time.Duration) {}

func (f *fakeController) GetGamesBetweenDates(_ time.Time, _ time.Time) ([]repository.Game, error) {
	return nil, nil
}

func (f *fakeController) GetGameInfo(_ string) (scraper.GameInfo, error) {
	return scraper.GameInfo{}, nil
}

func (f *fakeController) UpdateGame(_ scraper.GameInfo) {}

func (f *fakeController) FinalizeGame(_ scraper.GameInfo) {}

func (f *fakeController) Poll(ctx context.Context) error {
	if f.pollHook != nil {
		f.pollHook(ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pollCalls++
	return f.pollErr
}

func (f *fakeController) counts() (syncCalls, pollCalls int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.syncCalls, f.pollCalls
}

func TestParsePollInterval(t *testing.T) {
	testCases := map[string]struct {
		input string
		want  time.Duration
	}{
		"empty defaults":      {input: "", want: defaultPollInterval},
		"whitespace defaults": {input: "  ", want: defaultPollInterval},
		"invalid defaults":    {input: "not-a-duration", want: defaultPollInterval},
		"zero defaults":       {input: "0s", want: defaultPollInterval},
		"negative defaults":   {input: "-5s", want: defaultPollInterval},
		"custom duration":     {input: "2s", want: 2 * time.Second},
		"custom minutes":      {input: "1m30s", want: 90 * time.Second},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, parsePollInterval(tc.input))
		})
	}
}

func TestPollIntervalFromEnv(t *testing.T) {
	t.Setenv(pollIntervalEnvVar, "3s")
	assert.Equal(t, 3*time.Second, PollIntervalFromEnv())

	t.Setenv(pollIntervalEnvVar, "bogus")
	assert.Equal(t, 10*time.Second, PollIntervalFromEnv())

	t.Setenv(pollIntervalEnvVar, "")
	assert.Equal(t, 10*time.Second, PollIntervalFromEnv())
}

func TestNewReadsPollIntervalFromEnv(t *testing.T) {
	t.Setenv(pollIntervalEnvVar, "250ms")
	s := New(zerolog.Nop(), &fakeController{})
	assert.Equal(t, 250*time.Millisecond, s.pollInterval)
}

func TestScheduler_RunContextPollsAndStopsOnCancel(t *testing.T) {
	fake := &fakeController{}
	s := New(zerolog.Nop(), fake)
	s.pollInterval = 5 * time.Millisecond
	s.scheduleSyncInterval = time.Hour

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.RunContext(ctx) }()

	require.Eventually(t, func() bool {
		syncCalls, pollCalls := fake.counts()
		return syncCalls >= 1 && pollCalls >= 2
	}, time.Second, 5*time.Millisecond)

	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("RunContext did not return after context cancellation")
	}
}

func TestScheduler_RunContextAlreadyCanceled(t *testing.T) {
	fake := &fakeController{}
	s := New(zerolog.Nop(), fake)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	assert.NoError(t, s.RunContext(ctx))
	syncCalls, pollCalls := fake.counts()
	assert.Equal(t, 0, syncCalls)
	assert.Equal(t, 0, pollCalls)
}

func TestScheduler_RunContextLogsPollErrorAndContinues(t *testing.T) {
	fake := &fakeController{pollErr: errors.New("upstream down")}
	s := New(zerolog.Nop(), fake)
	s.pollInterval = 5 * time.Millisecond
	s.scheduleSyncInterval = time.Hour

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.RunContext(ctx) }()

	require.Eventually(t, func() bool {
		_, pollCalls := fake.counts()
		return pollCalls >= 3
	}, time.Second, 5*time.Millisecond)

	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("RunContext did not return after context cancellation")
	}
}

func TestScheduler_RunContextStopsWhenPollBlocksUntilCancel(t *testing.T) {
	blocked := make(chan struct{})
	release := make(chan struct{})
	fake := &fakeController{
		pollHook: func(ctx context.Context) {
			close(blocked)
			<-ctx.Done()
			close(release)
		},
	}
	s := New(zerolog.Nop(), fake)
	s.pollInterval = 5 * time.Millisecond
	s.scheduleSyncInterval = time.Hour

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.RunContext(ctx) }()

	select {
	case <-blocked:
	case <-time.After(time.Second):
		t.Fatal("poll was not invoked")
	}
	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("RunContext did not return after context cancellation")
	}
	select {
	case <-release:
	default:
		t.Fatal("poll should have observed context cancellation")
	}
}

func TestScheduler_NextScheduleSyncAtEasternMidnight(t *testing.T) {
	s := New(zerolog.Nop(), &fakeController{})
	now := time.Date(2025, time.March, 9, 12, 0, 0, 0, time.UTC)
	got := s.nextScheduleSyncAt(now)
	assert.Equal(t, time.Date(2025, time.March, 10, 4, 0, 0, 0, time.UTC), got.UTC())

	s.scheduleSyncInterval = 6 * time.Hour
	assert.Equal(t, now.Add(6*time.Hour), s.nextScheduleSyncAt(now))
}

func TestScheduler_RunSupportsCanceledContext(t *testing.T) {
	s := New(zerolog.Nop(), &fakeController{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		s.Run(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return after context cancellation")
	}
}

func TestScheduler_RunContextRetriesAfterFailedInitialSync(t *testing.T) {
	fake := &fakeController{syncErr: errors.New("schedule upstream down")}
	s := New(zerolog.Nop(), fake)
	s.pollInterval = time.Hour
	s.scheduleSyncInterval = time.Hour
	s.retryInitial = 5 * time.Millisecond
	s.retryMax = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.RunContext(ctx) }()

	require.Eventually(t, func() bool {
		syncCalls, _ := fake.counts()
		return syncCalls >= 3
	}, time.Second, 5*time.Millisecond)

	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("RunContext did not return after context cancellation")
	}
}

func TestScheduler_RunContextRunsPeriodicScheduleSync(t *testing.T) {
	fake := &fakeController{}
	s := New(zerolog.Nop(), fake)
	s.pollInterval = time.Hour
	s.scheduleSyncInterval = 5 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.RunContext(ctx) }()

	require.Eventually(t, func() bool {
		syncCalls, _ := fake.counts()
		return syncCalls >= 3
	}, time.Second, 5*time.Millisecond)

	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("RunContext did not return after context cancellation")
	}
}

func TestScheduler_RunContextRecoversAfterPeriodicSyncFailure(t *testing.T) {
	fake := &fakeController{syncErrs: []error{errors.New("transient"), nil, nil, nil}}
	s := New(zerolog.Nop(), fake)
	s.pollInterval = time.Hour
	s.scheduleSyncInterval = 5 * time.Millisecond
	s.retryInitial = 5 * time.Millisecond
	s.retryMax = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.RunContext(ctx) }()

	// One failed initial sync plus at least two successful periodic syncs.
	require.Eventually(t, func() bool {
		syncCalls, _ := fake.counts()
		return syncCalls >= 3
	}, time.Second, 5*time.Millisecond)

	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("RunContext did not return after context cancellation")
	}
}
