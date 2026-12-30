package facade

import (
	"context"
	"errors"
	"fmt"
	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/mlb/writer"
	"github.com/rmarken5/mini-score/service/internal/rest/user-agent"
	"sort"
	"sync"
	"time"
)

type (
	ScoreFacade interface {
		ProcessScores(ctx context.Context, date time.Time) (string, error)
	}

	ScoreFacadeImpl struct {
		gameFetcher  fetcher.GameFetcher
		scoreFetcher fetcher.ScoreFetcher
	}
)

func NewScoreFacadeImpl(gameFetcher fetcher.GameFetcher, scoreFetcher fetcher.ScoreFetcher) *ScoreFacadeImpl {
	return &ScoreFacadeImpl{
		gameFetcher:  gameFetcher,
		scoreFetcher: scoreFetcher,
	}
}

func ProcessScores(facade ScoreFacade, ctx context.Context, date time.Time) (string, error) {
	return facade.ProcessScores(ctx, date)
}

func (sf *ScoreFacadeImpl) ProcessScores(ctx context.Context, date time.Time) (string, error) {
	gamesPerLine := 1
	if !user_agent.IsMobile(ctx) {
		gamesPerLine = 3
	}

	games, err := sf.gameFetcher.FetchGames(ctx, date)
	if err != nil {
		return "", err
	}

	scores := make([]*fetcher.FetchScoreResponse, len(games))
	fetchErrs := make([]error, len(games))
	var wg sync.WaitGroup
	for i, game := range games {
		wg.Add(1)
		go func(i int, game fetcher.Game) {
			defer wg.Done()
			score, err := sf.scoreFetcher.FetchScore(ctx, game)
			if err != nil {
				fetchErrs[i] = fmt.Errorf("fetching score for game %d: %w", game.GamePk, err)
				return
			}
			scores[i] = &score
		}(i, game)
	}
	wg.Wait()

	if err := errors.Join(fetchErrs...); err != nil {
		return "", err
	}

	sort.Sort(fetcher.ByGameTime(scores))
	w := writer.NewPainter(gamesPerLine, date)
	s, err := w.Write(scores)
	if err != nil {
		return "", err
	}

	return s, nil
}
