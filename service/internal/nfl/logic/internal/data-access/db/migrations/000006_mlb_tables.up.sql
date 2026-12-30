CREATE TABLE IF NOT EXISTS mlb_game
(
    ID                     TEXT PRIMARY KEY            NOT NULL,
    GAME_TIME              TIMESTAMP WITH TIME ZONE   NOT NULL,
    STATUS_CODE            TEXT                       NOT NULL DEFAULT '',
    DETAILED_STATE         TEXT                       NOT NULL DEFAULT '',
    AWAY_TEAM              TEXT                       NOT NULL,
    HOME_TEAM              TEXT                       NOT NULL,
    AWAY_SCORE             INT                        NOT NULL DEFAULT 0,
    HOME_SCORE             INT                        NOT NULL DEFAULT 0,
    AWAY_HITS              INT                        NOT NULL DEFAULT 0,
    HOME_HITS              INT                        NOT NULL DEFAULT 0,
    AWAY_ERRORS            INT                        NOT NULL DEFAULT 0,
    HOME_ERRORS            INT                        NOT NULL DEFAULT 0,
    CURRENT_INNING         INT                        NOT NULL DEFAULT 0,
    CURRENT_INNING_ORDINAL TEXT                       NOT NULL DEFAULT '',
    INNING_HALF            TEXT                       NOT NULL DEFAULT '',
    CREATED_AT             TIMESTAMP WITH TIME ZONE   NOT NULL DEFAULT NOW(),
    UPDATED_AT             TIMESTAMP WITH TIME ZONE   NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_mlb_game_game_time ON mlb_game (game_time);

CREATE TABLE IF NOT EXISTS mlb_inning_score
(
    GAME_ID    TEXT                     NOT NULL REFERENCES MLB_GAME (ID) ON DELETE CASCADE,
    HALF       TEXT                     NOT NULL CHECK (HALF IN ('away', 'home')),
    INNING     INT                      NOT NULL,
    RUNS       INT                      NOT NULL DEFAULT 0,
    CREATED_AT TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    UPDATED_AT TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),

    PRIMARY KEY (GAME_ID, HALF, INNING)
);
