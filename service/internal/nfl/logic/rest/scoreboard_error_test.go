package rest

import (
	"errors"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestController_GetScoreboardForDatePropagatesErrors(t *testing.T) {
	date := time.Date(2026, time.December, 30, 0, 0, 0, 0, time.UTC)

	t.Run("quarter score query error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := repository.NewMockRepository(ctrl)
		c := &Controller{logger: zerolog.Nop(), repo: repo}

		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).
			Return(nil, errors.New("quarter score query failed"))

		_, err := c.GetScoreboardForDate(date)
		require.Error(t, err)
		require.Contains(t, err.Error(), "quarter score query failed")
	})

	t.Run("games query error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := repository.NewMockRepository(ctrl)
		c := &Controller{logger: zerolog.Nop(), repo: repo}

		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).
			Return(nil, nil)
		repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).
			Return(nil, errors.New("games query failed"))

		_, err := c.GetScoreboardForDate(date)
		require.Error(t, err)
		require.Contains(t, err.Error(), "games query failed")
	})
}
