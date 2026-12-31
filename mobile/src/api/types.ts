export const LEAGUES = ['nfl', 'mlb'] as const;

export type League = (typeof LEAGUES)[number];

export const GAME_STATUSES = ['pre', 'live', 'final', 'delayed', 'postponed', 'canceled'] as const;

export type GameStatus = (typeof GAME_STATUSES)[number];

export interface TeamScore {
  abbr: string;
  score: number;
}

export interface PeriodScores {
  away: number[];
  home: number[];
}

/** @deprecated Use {@link PeriodScores}; kept as an alias for existing imports. */
export type Innings = PeriodScores;

export interface Game {
  id: string;
  /** ISO 8601 kickoff/first-pitch time. */
  startTime: string;
  away: TeamScore;
  home: TeamScore;
  status: GameStatus;
  /** Display-ready status text, e.g. "Top 7th", "Q3 8:15", "Final", "7:05 PM". */
  detail: string;
  /** Per-inning runs (index 0 = inning 1). Only present for MLB games with inning data. */
  innings?: PeriodScores;
  /**
   * Per-quarter scores (index 0 = Q1; indices 4+ are overtime periods). Only
   * present for NFL games that have started/finished.
   */
  quarters?: PeriodScores;
}

export interface Scoreboard {
  date: string;
  league: League;
  games: Game[];
}

/** What we persist in AsyncStorage (and keep in the query cache) per league + date. */
export interface ScoreboardSnapshot {
  /** Strong ETag from the API, or "" when the response did not include one. */
  etag: string;
  board: Scoreboard;
  /** Epoch milliseconds when the snapshot was last confirmed fresh. */
  savedAt: number;
}

export class ScoreboardParseError extends Error {
  constructor(message = 'Scoreboard payload is not in the expected format.') {
    super(message);
    this.name = 'ScoreboardParseError';
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function isLeague(value: unknown): value is League {
  return value === 'nfl' || value === 'mlb';
}

export function isGameStatus(value: unknown): value is GameStatus {
  return typeof value === 'string' && (GAME_STATUSES as readonly string[]).includes(value);
}

function parseTeam(value: unknown, field: string): TeamScore {
  if (!isRecord(value)) {
    throw new ScoreboardParseError(`Game ${field} team is missing.`);
  }
  const { abbr, score } = value;
  if (typeof abbr !== 'string' || abbr.trim() === '') {
    throw new ScoreboardParseError(`Game ${field} team abbreviation is invalid.`);
  }
  if (typeof score !== 'number' || !Number.isFinite(score)) {
    throw new ScoreboardParseError(`Game ${field} team score is invalid.`);
  }
  return { abbr: abbr.trim(), score };
}

function parsePeriodValues(value: unknown): number[] | undefined {
  if (!Array.isArray(value) || value.length === 0) {
    return undefined;
  }
  const scores: number[] = [];
  for (const score of value) {
    if (typeof score !== 'number' || !Number.isFinite(score)) {
      return undefined;
    }
    scores.push(score);
  }
  return scores;
}

function parsePeriodScores(value: unknown): PeriodScores | undefined {
  if (!isRecord(value)) {
    return undefined;
  }
  const away = parsePeriodValues(value.away);
  const home = parsePeriodValues(value.home);
  if (!away || !home) {
    return undefined;
  }
  return { away, home };
}

function parseGame(value: unknown): Game {
  if (!isRecord(value)) {
    throw new ScoreboardParseError('Game entry is not an object.');
  }
  const { id, startTime, away, home, status, detail } = value;
  if (typeof id !== 'string' || id.trim() === '') {
    throw new ScoreboardParseError('Game id is invalid.');
  }
  if (typeof startTime !== 'string' || startTime.trim() === '') {
    throw new ScoreboardParseError('Game startTime is invalid.');
  }
  if (typeof detail !== 'string') {
    throw new ScoreboardParseError('Game detail is invalid.');
  }
  if (!isGameStatus(status)) {
    throw new ScoreboardParseError('Game status is not recognised.');
  }
  const innings = parsePeriodScores(value.innings);
  const quarters = parsePeriodScores(value.quarters);
  return {
    id: id.trim(),
    startTime,
    away: parseTeam(away, 'away'),
    home: parseTeam(home, 'home'),
    status,
    detail,
    ...(innings ? { innings } : {}),
    ...(quarters ? { quarters } : {}),
  };
}

/**
 * Minimal runtime validation of an API scoreboard payload. Returns a fresh,
 * normalised object so unexpected extra fields never leak into the app.
 */
export function parseScoreboard(value: unknown): Scoreboard {
  if (!isRecord(value)) {
    throw new ScoreboardParseError('Scoreboard payload is not an object.');
  }
  const { date, league, games } = value;
  if (typeof date !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(date)) {
    throw new ScoreboardParseError('Scoreboard date is invalid.');
  }
  if (!isLeague(league)) {
    throw new ScoreboardParseError('Scoreboard league is invalid.');
  }
  if (!Array.isArray(games)) {
    throw new ScoreboardParseError('Scoreboard games must be an array.');
  }
  return {
    date,
    league,
    games: games.map(parseGame),
  };
}
