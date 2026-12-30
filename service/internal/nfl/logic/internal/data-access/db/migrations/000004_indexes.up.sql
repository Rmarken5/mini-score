CREATE INDEX IF NOT EXISTS idx_game_game_time ON game (game_time);

CREATE INDEX IF NOT EXISTS idx_game_quarter_score_game_id ON game_quarter_score (game_id);

CREATE INDEX IF NOT EXISTS idx_game_quarter_score_team_id ON game_quarter_score (team_id);
