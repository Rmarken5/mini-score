-- Only remove the 32 teams that were seeded by 000002_second.up.sql and only
-- when they are not referenced by any game or quarter score. This avoids the
-- destructive blanket deletes of game, game_quarter_score, and team data
-- created after the migration was applied.
DELETE
FROM team
WHERE abbreviation IN (
    'NYJ', 'BUF', 'KC', 'DET', 'ATL', 'CAR', 'CLE', 'CIN',
    'IND', 'JAX', 'MIN', 'TB', 'NO', 'TEN', 'PIT', 'SF',
    'WSH', 'ARI', 'BAL', 'HOU', 'CHI', 'GB', 'DEN', 'LV',
    'NE', 'PHI', 'LAC', 'MIA', 'SEA', 'LAR', 'NYG', 'DAL'
)
  AND NOT EXISTS (
      SELECT 1 FROM game g
      WHERE g.away_team = team.id OR g.home_team = team.id
  )
  AND NOT EXISTS (
      SELECT 1 FROM game_quarter_score gqs
      WHERE gqs.team_id = team.id
  );
