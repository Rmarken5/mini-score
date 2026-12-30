package controller

import (
	"database/sql"
	"errors"
	"github.com/google/uuid"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/rest"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/http/scraper"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
	"os"
	"sync"
	"testing"
	"time"
)

func TestLogic_KeepScheduleSynchronized(t *testing.T) {

	var (
		repoGameOne = repository.Game{
			ID:        uuid.NewString(),
			GameTime:  time.Now(),
			Quarter:   "",
			GameClock: "",
			AwayTeam:  uuid.NewString(),
			HomeTeam:  uuid.NewString(),
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
			DeletedAt: nil,
		}
	)

	testCases := map[string]struct {
		mockScraper   func(ctrl *gomock.Controller) *scraper.MockScheduleScraper
		mockRepo      func(ctrl *gomock.Controller) *repository.MockRepository
		mockRequester func(ctrl *gomock.Controller) *rest.MockRequester
	}{
		"should insert game when game doesn't exist": {
			mockScraper: func(ctrl *gomock.Controller) *scraper.MockScheduleScraper {
				mockScraper := scraper.NewMockScheduleScraper(ctrl)
				mockScraper.EXPECT().FetchScheduleContext(gomock.Any()).Return([]scraper.Week{{
					Text:  uuid.NewString(),
					Label: uuid.NewString(),
					StartDate: scraper.CustomTime{
						Time: time.Now(),
					},
					EndDate: scraper.CustomTime{
						Time: time.Now(),
					},
					SeasonType: 1,
					WeekNumber: 1,
					Year:       2023,
					URL:        uuid.NewString(),
					IsActive:   true,
				},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
				}, nil).AnyTimes()
				mockScraper.EXPECT().FetchGamesForWeeksContext(gomock.Any(), gomock.Any()).Return(scraper.Games{
					"20230911": {
						scraper.Game{
							ID:          "12345",
							Competitors: []scraper.Competitor{{Abbrev: "SF"}, {Abbrev: "PIT"}},
							Date:        "2023-09-10T13:00Z",
							TBD:         false,
							Completed:   false,
							Link:        "",
							Teams:       []scraper.NFLTeam{{Abbrev: "SF"}, {Abbrev: "PIT"}},
							IsTie:       false,
							TimeValid:   false,
						},
					},
				}, nil).AnyTimes()

				return mockScraper
			},
			mockRepo: func(ctrl *gomock.Controller) *repository.MockRepository {
				mockRepo := repository.NewMockRepository(ctrl)
				mockRepo.EXPECT().GetGame(gomock.Any()).Return(repository.Game{}, repository.ErrNoGame).AnyTimes()
				mockRepo.EXPECT().InsertGameWithQuarterScores(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
				mockRepo.EXPECT().GetTeamByAbv(gomock.Any()).Return(&repository.Team{ID: uuid.New()}, nil).AnyTimes()
				return mockRepo
			},
		},
		"should continue when insert fails": {
			mockScraper: func(ctrl *gomock.Controller) *scraper.MockScheduleScraper {
				mockScraper := scraper.NewMockScheduleScraper(ctrl)
				mockScraper.EXPECT().FetchScheduleContext(gomock.Any()).Return([]scraper.Week{{
					Text:  uuid.NewString(),
					Label: uuid.NewString(),
					StartDate: scraper.CustomTime{
						Time: time.Now(),
					},
					EndDate: scraper.CustomTime{
						Time: time.Now(),
					},
					SeasonType: 1,
					WeekNumber: 1,
					Year:       2023,
					URL:        uuid.NewString(),
					IsActive:   true,
				},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
				}, nil).AnyTimes()
				mockScraper.EXPECT().FetchGamesForWeeksContext(gomock.Any(), gomock.Any()).Return(scraper.Games{
					"20230911": {
						scraper.Game{
							ID:          "12345",
							Competitors: []scraper.Competitor{{Abbrev: "SF"}, {Abbrev: "PIT"}},
							Date:        "2023-09-10T13:00Z",
							TBD:         false,
							Completed:   false,
							Link:        "",
							Teams:       []scraper.NFLTeam{{Abbrev: "SF"}, {Abbrev: "PIT"}},
							IsTie:       false,
							TimeValid:   false,
						},
					},
				}, nil).AnyTimes()

				return mockScraper
			},
			mockRepo: func(ctrl *gomock.Controller) *repository.MockRepository {
				mockRepo := repository.NewMockRepository(ctrl)
				mockRepo.EXPECT().GetGame(gomock.Any()).Return(repository.Game{}, repository.ErrNoGame).AnyTimes()
				mockRepo.EXPECT().InsertGameWithQuarterScores(gomock.Any(), gomock.Any()).Return(errors.New("error")).AnyTimes()
				mockRepo.EXPECT().GetTeamByAbv(gomock.Any()).Return(&repository.Team{ID: uuid.New()}, nil).AnyTimes()
				return mockRepo
			},
		},
		"should continue when update when game exists": {
			mockScraper: func(ctrl *gomock.Controller) *scraper.MockScheduleScraper {
				mockScraper := scraper.NewMockScheduleScraper(ctrl)
				mockScraper.EXPECT().FetchScheduleContext(gomock.Any()).Return([]scraper.Week{{
					Text:  uuid.NewString(),
					Label: uuid.NewString(),
					StartDate: scraper.CustomTime{
						Time: time.Now(),
					},
					EndDate: scraper.CustomTime{
						Time: time.Now(),
					},
					SeasonType: 1,
					WeekNumber: 1,
					Year:       2023,
					URL:        uuid.NewString(),
					IsActive:   true,
				},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
				}, nil).AnyTimes()
				mockScraper.EXPECT().FetchGamesForWeeksContext(gomock.Any(), gomock.Any()).Return(scraper.Games{
					"20230911": {
						scraper.Game{
							ID:          "12345",
							Competitors: []scraper.Competitor{{Abbrev: "SF"}, {Abbrev: "PIT"}},
							Date:        "2023-09-10T13:00Z",
							TBD:         false,
							Completed:   false,
							Link:        "",
							Teams:       []scraper.NFLTeam{{Abbrev: "SF"}, {Abbrev: "PIT"}},
							IsTie:       false,
							TimeValid:   false,
						},
					},
				}, nil).AnyTimes()

				return mockScraper
			},
			mockRepo: func(ctrl *gomock.Controller) *repository.MockRepository {
				mockRepo := repository.NewMockRepository(ctrl)
				mockRepo.EXPECT().GetGame(gomock.Any()).Return(repoGameOne, nil).AnyTimes()
				mockRepo.EXPECT().UpdateGameTime(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
				mockRepo.EXPECT().UpdateQuarterScore(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
				mockRepo.EXPECT().GetTeamByAbv(gomock.Any()).Return(&repository.Team{ID: uuid.New()}, nil).AnyTimes()
				return mockRepo
			},
		},
		"should continue when update fails": {
			mockScraper: func(ctrl *gomock.Controller) *scraper.MockScheduleScraper {
				mockScraper := scraper.NewMockScheduleScraper(ctrl)
				mockScraper.EXPECT().FetchScheduleContext(gomock.Any()).Return([]scraper.Week{{
					Text:  uuid.NewString(),
					Label: uuid.NewString(),
					StartDate: scraper.CustomTime{
						Time: time.Now(),
					},
					EndDate: scraper.CustomTime{
						Time: time.Now(),
					},
					SeasonType: 1,
					WeekNumber: 1,
					Year:       2023,
					URL:        uuid.NewString(),
					IsActive:   true,
				},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
				}, nil).AnyTimes()
				mockScraper.EXPECT().FetchGamesForWeeksContext(gomock.Any(), gomock.Any()).Return(scraper.Games{
					"20230911": {
						scraper.Game{
							ID:          "12345",
							Competitors: []scraper.Competitor{{Abbrev: "SF"}, {Abbrev: "PIT"}},
							Date:        "2023-09-10T13:00Z",
							TBD:         false,
							Completed:   false,
							Link:        "",
							Teams:       []scraper.NFLTeam{{Abbrev: "SF"}, {Abbrev: "PIT"}},
							IsTie:       false,
							TimeValid:   false,
						},
					},
				}, nil).AnyTimes()

				return mockScraper
			},
			mockRepo: func(ctrl *gomock.Controller) *repository.MockRepository {
				mockRepo := repository.NewMockRepository(ctrl)
				mockRepo.EXPECT().GetGame(gomock.Any()).Return(repoGameOne, nil).AnyTimes()
				mockRepo.EXPECT().UpdateGameTime(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
				mockRepo.EXPECT().UpdateQuarterScore(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(errors.New("error")).AnyTimes()
				mockRepo.EXPECT().GetTeamByAbv(gomock.Any()).Return(&repository.Team{ID: uuid.New()}, nil).AnyTimes()
				return mockRepo
			},
		},
		"should continue when getGame fails": {
			mockScraper: func(ctrl *gomock.Controller) *scraper.MockScheduleScraper {
				mockScraper := scraper.NewMockScheduleScraper(ctrl)
				mockScraper.EXPECT().FetchScheduleContext(gomock.Any()).Return([]scraper.Week{{
					Text:  uuid.NewString(),
					Label: uuid.NewString(),
					StartDate: scraper.CustomTime{
						Time: time.Now(),
					},
					EndDate: scraper.CustomTime{
						Time: time.Now(),
					},
					SeasonType: 1,
					WeekNumber: 1,
					Year:       2023,
					URL:        uuid.NewString(),
					IsActive:   true,
				},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
				}, nil).AnyTimes()
				mockScraper.EXPECT().FetchGamesForWeeksContext(gomock.Any(), gomock.Any()).Return(scraper.Games{
					"20230911": {
						scraper.Game{
							ID:          "12345",
							Competitors: []scraper.Competitor{{Abbrev: "SF"}, {Abbrev: "PIT"}},
							Date:        "2023-09-10T13:00Z",
							TBD:         false,
							Completed:   false,
							Link:        "",
							Teams:       []scraper.NFLTeam{{Abbrev: "SF"}, {Abbrev: "PIT"}},
							IsTie:       false,
							TimeValid:   false,
						},
					},
				}, nil).AnyTimes()

				return mockScraper
			},
			mockRepo: func(ctrl *gomock.Controller) *repository.MockRepository {
				mockRepo := repository.NewMockRepository(ctrl)
				mockRepo.EXPECT().GetGame(gomock.Any()).Return(repository.Game{}, errors.New("error")).AnyTimes()
				return mockRepo
			},
		},
		"should continue when FetchGamesForWeeks fails": {
			mockScraper: func(ctrl *gomock.Controller) *scraper.MockScheduleScraper {
				mockScraper := scraper.NewMockScheduleScraper(ctrl)
				mockScraper.EXPECT().FetchScheduleContext(gomock.Any()).Return([]scraper.Week{{
					Text:  uuid.NewString(),
					Label: uuid.NewString(),
					StartDate: scraper.CustomTime{
						Time: time.Now(),
					},
					EndDate: scraper.CustomTime{
						Time: time.Now(),
					},
					SeasonType: 1,
					WeekNumber: 1,
					Year:       2023,
					URL:        uuid.NewString(),
					IsActive:   true,
				},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
					{
						Text:  uuid.NewString(),
						Label: uuid.NewString(),
						StartDate: scraper.CustomTime{
							Time: time.Now(),
						},
						EndDate: scraper.CustomTime{
							Time: time.Now(),
						},
						SeasonType: 1,
						WeekNumber: 1,
						Year:       2023,
						URL:        uuid.NewString(),
						IsActive:   true,
					},
				}, nil).AnyTimes()
				mockScraper.EXPECT().FetchGamesForWeeksContext(gomock.Any(), gomock.Any()).Return(make(scraper.Games), errors.New("error")).AnyTimes()

				return mockScraper
			},
		},
		"should continue when FetchSchedule fails": {
			mockScraper: func(ctrl *gomock.Controller) *scraper.MockScheduleScraper {
				mockScraper := scraper.NewMockScheduleScraper(ctrl)
				mockScraper.EXPECT().FetchScheduleContext(gomock.Any()).Return([]scraper.Week(nil), errors.New("error")).AnyTimes()

				return mockScraper
			},
		},
	}

	for name, tc := range testCases {
		name := name
		tc := tc
		t.Run(name, func(t *testing.T) {
			exitChannel := make(chan bool)
			ctrl := gomock.NewController(t)
			var mockRepository *repository.MockRepository
			if tc.mockRepo != nil {
				mockRepository = tc.mockRepo(ctrl)
			}

			var mockRequester *rest.MockRequester
			if tc.mockRequester != nil {
				mockRequester = tc.mockRequester(ctrl)
			}

			var mockScheduleScraper *scraper.MockScheduleScraper
			if tc.mockScraper != nil {
				mockScheduleScraper = tc.mockScraper(ctrl)
			}

			l := Logic{
				logger:               zerolog.New(os.Stdout),
				scrapper:             mockScheduleScraper,
				repo:                 mockRepository,
				requester:            mockRequester,
				gameTeamQuarterCache: nil,
				scoreCacheLock:       sync.RWMutex{},
				clockCache:           nil,
				clockCacheLock:       sync.RWMutex{},
			}

			go func() {
				l.KeepScheduleSynchronized(exitChannel, time.Second)
			}()

			exitChannel <- true

		})
	}
}

func TestLogic_UpdateGame(t *testing.T) {

	testCases := map[string]struct {
		mockRepo     func(ctrl *gomock.Controller) *repository.MockRepository
		haveGameInfo scraper.GameInfo
		haveLogic    func(mockRepository *repository.MockRepository) *Logic
	}{
		"should insert scores for quarters when they don't exist": {
			mockRepo: func(ctrl *gomock.Controller) *repository.MockRepository {
				mockRepository := repository.NewMockRepository(ctrl)
				mockRepository.EXPECT().GetQuarterScoreBy(gomock.Any(), gomock.Any(), gomock.Any()).Return(repository.GameQuarterScore{}, repository.ErrNoQuarterScore).Times(2)
				mockRepository.EXPECT().InsertQuarterScore(gomock.Any()).Return(nil).Times(2)

				return mockRepository
			},
			haveGameInfo: scraper.GameInfo{
				GameID:     "123",
				SeasonType: 0,
				Status: scraper.Status{
					Desc:  "",
					Det:   "",
					ID:    "",
					State: "",
				},
				StatusState: "",
				Tbd:         false,
				Tms: []scraper.Tms{
					{
						Abbrev:           "ABC",
						DisplayName:      "",
						ShortDisplayName: "",
						Records:          nil,
						IsHome:           false,
						Linescores: []scraper.Linescores{
							{DisplayValue: "7"},
						},
						Score:  "",
						Winner: false,
					},
					{
						Abbrev:           "DEF",
						DisplayName:      "",
						ShortDisplayName: "",
						Records:          nil,
						IsHome:           false,
						Linescores: []scraper.Linescores{
							{DisplayValue: "10"},
						},
						Score:  "",
						Winner: false,
					},
				},
			},
			haveLogic: func(mockRepository *repository.MockRepository) *Logic {
				l := &Logic{
					logger: zerolog.Nop(), repo: mockRepository,
					gameTeamQuarterCache: make(map[string]int),
				}
				return l
			},
		},
		"should update scores for quarters when they exist": {
			mockRepo: func(ctrl *gomock.Controller) *repository.MockRepository {
				mockRepository := repository.NewMockRepository(ctrl)
				mockRepository.EXPECT().GetQuarterScoreBy(gomock.Any(), gomock.Any(), gomock.Any()).Return(repository.GameQuarterScore{}, nil).Times(2)
				mockRepository.EXPECT().UpdateQuarterScore(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).Times(2)

				return mockRepository
			},
			haveGameInfo: scraper.GameInfo{
				GameID:     "123",
				SeasonType: 0,
				Status: scraper.Status{
					Desc:  "",
					Det:   "",
					ID:    "",
					State: "",
				},
				StatusState: "",
				Tbd:         false,
				Tms: []scraper.Tms{
					{
						Abbrev:           "ABC",
						DisplayName:      "",
						ShortDisplayName: "",
						Records:          nil,
						IsHome:           false,
						Linescores: []scraper.Linescores{
							{DisplayValue: "7"},
						},
						Score:  "",
						Winner: false,
					},
					{
						Abbrev:           "DEF",
						DisplayName:      "",
						ShortDisplayName: "",
						Records:          nil,
						IsHome:           false,
						Linescores: []scraper.Linescores{
							{DisplayValue: "10"},
						},
						Score:  "",
						Winner: false,
					},
				},
			},
			haveLogic: func(mockRepository *repository.MockRepository) *Logic {
				l := &Logic{
					logger: zerolog.Nop(), repo: mockRepository,
					gameTeamQuarterCache: make(map[string]int),
				}
				return l
			},
		},
		"should skip processing when cache is current": {

			mockRepo: func(ctrl *gomock.Controller) *repository.MockRepository {
				mockRepository := repository.NewMockRepository(ctrl)
				mockRepository.EXPECT().GetQuarterScoreBy(gomock.Any(), gomock.Any(), gomock.Any()).Return(repository.GameQuarterScore{}, nil).Times(0)
				mockRepository.EXPECT().UpdateQuarterScore(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).Times(0)

				return mockRepository
			},
			haveGameInfo: scraper.GameInfo{
				GameID:     "123",
				SeasonType: 0,
				Status: scraper.Status{
					Desc:  "",
					Det:   "",
					ID:    "",
					State: "",
				},
				StatusState: "",
				Tbd:         false,
				Tms: []scraper.Tms{
					{
						Abbrev:           "ABC",
						DisplayName:      "",
						ShortDisplayName: "",
						Records:          nil,
						IsHome:           false,
						Linescores: []scraper.Linescores{
							{DisplayValue: "7"},
						},
						Score:  "",
						Winner: false,
					},
					{
						Abbrev:           "DEF",
						DisplayName:      "",
						ShortDisplayName: "",
						Records:          nil,
						IsHome:           false,
						Linescores: []scraper.Linescores{
							{DisplayValue: "10"},
						},
						Score:  "",
						Winner: false,
					},
				},
			},
			haveLogic: func(mockRepository *repository.MockRepository) *Logic {
				gameTeamQuarterCache := make(map[string]int)
				gameTeamQuarterCache["123|ABC|1"] = 7
				gameTeamQuarterCache["123|DEF|1"] = 10
				l := &Logic{
					logger: zerolog.Nop(), repo: mockRepository,
					gameTeamQuarterCache: gameTeamQuarterCache,
				}
				return l
			},
		},
	}

	for name, tc := range testCases {
		name := name
		tc := tc
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			var mockRepo *repository.MockRepository
			if tc.mockRepo != nil {
				mockRepo = tc.mockRepo(ctrl)
			}
			var logic *Logic
			if tc.haveLogic != nil {
				logic = tc.haveLogic(mockRepo)
			}
			assert.NoError(t, logic.updateGameQuarterScore(tc.haveGameInfo))
		})
	}

}

func TestLogic_GetGamesBetweenDates(t *testing.T) {
	var myErr = errors.New("error")
	testCases := map[string]struct {
		mockRepo      func(ctrl *gomock.Controller) *repository.MockRepository
		expectedError error
	}{
		"should get games from between dates from repo": {
			mockRepo: func(ctrl *gomock.Controller) *repository.MockRepository {
				mockRepo := repository.NewMockRepository(ctrl)
				mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game{}, nil)
				return mockRepo
			},
		},
		"should log and return error from repo": {
			mockRepo: func(ctrl *gomock.Controller) *repository.MockRepository {
				mockRepo := repository.NewMockRepository(ctrl)
				mockRepo.EXPECT().GetGames(gomock.Any(), gomock.Any()).Return([]repository.Game(nil), myErr)
				return mockRepo
			},
			expectedError: myErr,
		},
	}
	for name, tc := range testCases {
		name := name
		tc := tc
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			var mockRepo *repository.MockRepository
			if tc.mockRepo != nil {
				mockRepo = tc.mockRepo(ctrl)
			}

			l := Logic{
				logger:               zerolog.New(os.Stdout),
				scrapper:             nil,
				repo:                 mockRepo,
				requester:            nil,
				gameTeamQuarterCache: nil,
				scoreCacheLock:       sync.RWMutex{},
				clockCache:           nil,
				clockCacheLock:       sync.RWMutex{},
			}

			_, err := l.GetGamesBetweenDates(time.Now(), time.Now())
			assert.ErrorIs(t, err, tc.expectedError)
		})
	}
}

func TestLogic_GetGameInfo(t *testing.T) {
	var myErr = errors.New("error")
	testCases := map[string]struct {
		mockScraper   func(ctrl *gomock.Controller) *scraper.MockScheduleScraper
		expectedError error
	}{
		"should get gameInfo from scraper": {
			mockScraper: func(ctrl *gomock.Controller) *scraper.MockScheduleScraper {
				mockScheduleScraper := scraper.NewMockScheduleScraper(ctrl)
				mockScheduleScraper.EXPECT().FetchGameInfo(gomock.Any()).Return(scraper.GameInfo{}, nil)
				return mockScheduleScraper
			},
		},
		"should log and return error from scraper": {
			mockScraper: func(ctrl *gomock.Controller) *scraper.MockScheduleScraper {
				mockScheduleScraper := scraper.NewMockScheduleScraper(ctrl)
				mockScheduleScraper.EXPECT().FetchGameInfo(gomock.Any()).Return(scraper.GameInfo{}, myErr)
				return mockScheduleScraper
			},
			expectedError: myErr,
		},
	}
	for name, tc := range testCases {
		name := name
		tc := tc
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			var mockScraper *scraper.MockScheduleScraper
			if tc.mockScraper != nil {
				mockScraper = tc.mockScraper(ctrl)
			}

			l := Logic{
				logger:               zerolog.New(os.Stdout),
				scrapper:             mockScraper,
				repo:                 nil,
				requester:            nil,
				gameTeamQuarterCache: nil,
				scoreCacheLock:       sync.RWMutex{},
				clockCache:           nil,
				clockCacheLock:       sync.RWMutex{},
			}

			_, err := l.GetGameInfo(uuid.NewString())
			assert.ErrorIs(t, err, tc.expectedError)
		})
	}
}

func validScraperGame() scraper.Game {
	return scraper.Game{
		ID:          "game-1",
		Competitors: []scraper.Competitor{{Abbrev: "SF"}, {Abbrev: "PIT"}},
		Date:        "2023-09-10T13:00Z",
		Teams:       []scraper.NFLTeam{{Abbrev: "SF"}, {Abbrev: "PIT"}},
	}
}

func TestValidateScraperGame(t *testing.T) {
	testCases := map[string]struct {
		game    scraper.Game
		wantErr string
	}{
		"valid game": {
			game: validScraperGame(),
		},
		"short competitors": {
			game: func() scraper.Game {
				g := validScraperGame()
				g.Competitors = []scraper.Competitor{{Abbrev: "SF"}}
				return g
			}(),
			wantErr: "competitors",
		},
		"short teams": {
			game: func() scraper.Game {
				g := validScraperGame()
				g.Teams = []scraper.NFLTeam{{Abbrev: "SF"}}
				return g
			}(),
			wantErr: "teams",
		},
		"tbd game": {
			game: func() scraper.Game {
				g := validScraperGame()
				g.TBD = true
				return g
			}(),
			wantErr: "TBD",
		},
		"tbd competitor abbreviation": {
			game: func() scraper.Game {
				g := validScraperGame()
				g.Competitors = []scraper.Competitor{{Abbrev: "TBD"}, {Abbrev: "PIT"}}
				return g
			}(),
			wantErr: "unknown competitor abbreviation",
		},
		"unknown team abbreviation": {
			game: func() scraper.Game {
				g := validScraperGame()
				g.Teams = []scraper.NFLTeam{{Abbrev: ""}, {Abbrev: "PIT"}}
				return g
			}(),
			wantErr: "unknown team abbreviation",
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			err := validateScraperGame(tc.game)
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestLogic_processGameValidation(t *testing.T) {
	testCases := map[string]struct {
		game    scraper.Game
		wantErr string
	}{
		"short competitors": {
			game: func() scraper.Game {
				g := validScraperGame()
				g.Competitors = nil
				return g
			}(),
			wantErr: "competitors",
		},
		"short teams": {
			game: func() scraper.Game {
				g := validScraperGame()
				g.Teams = nil
				return g
			}(),
			wantErr: "teams",
		},
		"tbd": {
			game: func() scraper.Game {
				g := validScraperGame()
				g.TBD = true
				return g
			}(),
			wantErr: "TBD",
		},
		"tbd abbreviation": {
			game: func() scraper.Game {
				g := validScraperGame()
				g.Competitors = []scraper.Competitor{{Abbrev: "SF"}, {Abbrev: "TBD"}}
				return g
			}(),
			wantErr: "unknown competitor abbreviation",
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockRepo := repository.NewMockRepository(ctrl)
			l := &Logic{logger: zerolog.Nop(), repo: mockRepo}
			err := l.processGame(tc.game)
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestLogic_processGameUnknownTeam(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockRepo := repository.NewMockRepository(ctrl)
	mockRepo.EXPECT().GetGame("game-1").Return(repository.Game{}, repository.ErrNoGame)
	mockRepo.EXPECT().GetTeamByAbv("SF").Return(nil, errors.Join(sql.ErrNoRows, repository.ErrNoTeam))
	l := &Logic{logger: zerolog.Nop(), repo: mockRepo}

	err := l.processGame(validScraperGame())
	assert.ErrorIs(t, err, repository.ErrNoTeam)
	assert.ErrorContains(t, err, "unable to find team")
}

func TestLogic_insertGameWithQuarterScores(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockRepo := repository.NewMockRepository(ctrl)
	mockRepo.EXPECT().GetTeamByAbv("SF").Return(&repository.Team{ID: uuid.New()}, nil)
	mockRepo.EXPECT().GetTeamByAbv("PIT").Return(&repository.Team{ID: uuid.New()}, nil)
	mockRepo.EXPECT().InsertGameWithQuarterScores(gomock.Any(), gomock.Any()).DoAndReturn(
		func(game repository.Game, quarterScores []repository.GameQuarterScore) error {
			assert.Equal(t, "game-1", game.ID)
			assert.Len(t, quarterScores, 8)
			teams := map[string]int{}
			quarters := map[string]bool{}
			for _, score := range quarterScores {
				assert.Equal(t, "game-1", score.GameID)
				assert.Equal(t, 0, score.Score)
				teams[score.TeamID]++
				quarters[score.Quarter] = true
			}
			assert.Equal(t, map[string]int{"SF": 4, "PIT": 4}, teams)
			assert.Equal(t, map[string]bool{"1": true, "2": true, "3": true, "4": true}, quarters)
			return nil
		},
	)
	l := &Logic{logger: zerolog.Nop(), repo: mockRepo}

	assert.NoError(t, l.insertGame(validScraperGame()))
}

func TestLogic_cache(t *testing.T) {
	l := &Logic{
		logger: zerolog.Nop(),
		gameTeamQuarterCache: map[string]int{
			"game-1|ABC|1":  7,
			"game-1|DEF|2":  10,
			"game-10|ABC|1": 14,
			"game-2|ABC|1":  21,
		},
	}
	assert.Equal(t, "game-1|ABC|1", scoreCacheKey("game-1", "ABC", "1"))

	l.clearGameCache("game-1")
	assert.Equal(t, map[string]int{
		"game-10|ABC|1": 14,
		"game-2|ABC|1":  21,
	}, l.gameTeamQuarterCache)
}

func finalizeGameInfo() scraper.GameInfo {
	return scraper.GameInfo{
		GameID: "123",
		Tms: []scraper.Tms{
			{Abbrev: "ABC", Linescores: []scraper.Linescores{{DisplayValue: "7"}}},
			{Abbrev: "DEF", Linescores: []scraper.Linescores{{DisplayValue: "10"}}},
		},
	}
}

func TestLogic_FinalizeGame(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockRepo := repository.NewMockRepository(ctrl)
	mockRepo.EXPECT().GetQuarterScoreBy("123", "ABC", "1").Return(repository.GameQuarterScore{}, nil)
	mockRepo.EXPECT().GetQuarterScoreBy("123", "DEF", "1").Return(repository.GameQuarterScore{}, nil)
	mockRepo.EXPECT().UpdateQuarterScore(7, "123", "ABC", "1").Return(nil)
	mockRepo.EXPECT().UpdateQuarterScore(10, "123", "DEF", "1").Return(nil)
	mockRepo.EXPECT().UpdateQuarterGameClock("123", "F", "Final").Return(nil)

	l := &Logic{
		logger: zerolog.Nop(),
		repo:   mockRepo,
		gameTeamQuarterCache: map[string]int{
			"123|ABC|1": 0,
			"123|DEF|1": 0,
		},
		clockCache: map[string]string{"123": "12:34"},
	}

	l.FinalizeGame(finalizeGameInfo())

	assert.Empty(t, l.gameTeamQuarterCache)
	assert.Empty(t, l.clockCache)
}

func TestLogic_UpdateGameSynchronous(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockRepo := repository.NewMockRepository(ctrl)
	mockRequester := rest.NewMockRequester(ctrl)

	mockRepo.EXPECT().GetQuarterScoreBy("123", "ABC", "1").Return(repository.GameQuarterScore{}, nil)
	mockRepo.EXPECT().GetQuarterScoreBy("123", "DEF", "1").Return(repository.GameQuarterScore{}, nil)
	mockRepo.EXPECT().UpdateQuarterScore(7, "123", "ABC", "1").Return(nil)
	mockRepo.EXPECT().UpdateQuarterScore(10, "123", "DEF", "1").Return(nil)
	mockRepo.EXPECT().UpdateQuarterGameClock("123", "2", "12:34").Return(nil)

	var response rest.ScoreboardResponse
	response.Content.SBData.Events = []rest.Event{{
		UID: "espn:123",
	}}
	response.Content.SBData.Events[0].Status.DisplayClock = "12:34"
	response.Content.SBData.Events[0].Status.Period = 2
	mockRequester.EXPECT().GetScoreboard().Return(response, nil)

	l := &Logic{
		logger:               zerolog.Nop(),
		repo:                 mockRepo,
		requester:            mockRequester,
		gameTeamQuarterCache: map[string]int{},
		clockCache:           map[string]string{},
	}

	l.UpdateGame(finalizeGameInfo())

	// UpdateGame is synchronous, so caches are already populated on return.
	assert.Equal(t, map[string]int{"123|ABC|1": 7, "123|DEF|1": 10}, l.gameTeamQuarterCache)
	assert.Equal(t, "12:34", l.clockCacheByGameID("123"))
}

func TestLogic_GetScoreboardCachesWithinTTL(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockRequester := rest.NewMockRequester(ctrl)

	var response rest.ScoreboardResponse
	response.Content.SBData.Events = []rest.Event{{
		UID: "espn:123",
	}}
	response.Content.SBData.Events[0].Status.DisplayClock = "12:34"
	response.Content.SBData.Events[0].Status.Period = 2

	mockRequester.EXPECT().GetScoreboard().Return(response, nil).Times(2)

	l := &Logic{
		logger:    zerolog.Nop(),
		requester: mockRequester,
	}

	clock, period, err := l.getClockAndPeriodForGameID("123")
	assert.NoError(t, err)
	assert.Equal(t, "12:34", clock)
	assert.Equal(t, "2", period)

	// Second call within the TTL should be served from cache.
	clock, period, err = l.getClockAndPeriodForGameID("123")
	assert.NoError(t, err)
	assert.Equal(t, "12:34", clock)
	assert.Equal(t, "2", period)

	// Expire the cache and verify a fresh fetch occurs.
	l.scoreboardFetchedAt = time.Now().Add(-2 * scoreboardCacheTTL)
	clock, period, err = l.getClockAndPeriodForGameID("123")
	assert.NoError(t, err)
	assert.Equal(t, "12:34", clock)
	assert.Equal(t, "2", period)
}
