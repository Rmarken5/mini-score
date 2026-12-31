# Mini Score — mobile app

Mini Score is a deliberately simple scoreboard for people who want only scores.
Two leagues (NFL and MLB), one screen, no accounts, no favorites, no settings,
no chat. Built with Expo (managed workflow), React Native, and TypeScript.

The app lives in `mobile/` inside the Mini Score repository. The Go service in
`service/` (deployed separately) provides the read-only scoreboard API.

## What's in the box

- **One screen** (`src/screens/ScoreboardScreen.tsx`): `mini-score` wordmark,
  an `NFL | MLB` segmented control, a horizontally scrollable 15-day strip
  (centred on today at launch), and the list of games.
- **Month calendar for any date** (`src/components/DatePickerModal.tsx`): tap
  the date in the meta row to open a calendar built from plain React Native
  views and `Pressable`s (no native date-picker package). It has a fixed
  Sunday-first 6×7 grid, previous/next month navigation and a "Today" shortcut.
  Picking a day queries that date and re-centres the 15-day strip on it
  (selected date − 7 … selected date + 7); while the strip is anchored on
  another date, today's chip is only marked "Today" when it falls inside that
  window. A "Today" pill beside the date (shown whenever another date is
  selected) and the calendar's "Today" button both jump back to today and
  re-centre the strip on it.
- **MLB inning line scores**: when an MLB game includes per-inning runs, its
  card shows a compact baseball-style line-score grid under the team rows
  (inning headers `1..N`, away/home rows, extra innings supported, missing
  entries shown as `–`). NFL cards and MLB games without inning data look
  exactly as before.
- **NFL quarter-by-quarter line scores**: when an NFL game includes per-quarter
  scores, the card's top row shows a compact quarter table in place of the
  simple team lines — a header (`1 2 3 4 F`, with `OT` / `2OT` / ... for
  overtime), away/home abbreviated rows with each period's points, and the
  final total in the `F` column (leader bold, trailing side muted). Status
  detail, live indicator and warning styling stay on the right. Pre-game NFL
  cards keep the simple away/home lines.
- **Light and dark palettes** driven by the system colour scheme
  (`src/theme.ts`), system fonts, plain `StyleSheet`. No UI kit, no icon
  library, no navigation library, no Redux/Zustand, no NativeWind.
- **Cache-first data loading** with TanStack Query, AsyncStorage snapshots and
  HTTP ETags (`src/api/`, `src/hooks/useScoreboard.ts`).
- **Live polling** every 30 s only while the current board contains a game with
  `status === "live"` and the app is in the foreground. Boards without a live
  game never poll.
- **Pull-to-refresh**, safe-area handling for notches/home indicators, and a
  status bar that follows the light/dark theme.
- **Footer links** (`src/components/AppFooter.tsx`): a quiet persistent
  "mini-score website ↗" link opens the live scoreboard website in the browser,
  and a quiet "♥ Tip the developer" pill opens the creator's Ko-fi page
  (`https://ko-fi.com/markenshop`, overridable with `EXPO_PUBLIC_TIP_URL`) in
  an in-app browser tab (Chrome Custom Tabs on Android) with a fallback to the
  system browser. The tip pill is never shown on iOS (Apple requires in-app
  purchase for tips outside the US storefront). On Google Play the tip must
  stay a direct, optional creator tip with 100% going to the developer and no
  digital perk in return.

## Prerequisites

- Node.js 24 LTS (CI uses Node 24; the project was also tested on Node 26).
- npm (a `package-lock.json` is committed).
- To run on a device/simulator: the **Expo Go** app (SDK 58) or a development
  build, plus Xcode (iOS) / Android Studio (Android) for simulators.
- Optional, for store builds: an Expo account and the EAS CLI
  (`npm install --global eas-cli`).

## Install and run

```bash
cd mobile
npm install          # or: npm ci
npx expo start       # then press i (iOS), a (Android), or w (web)
```

Other entry points:

```bash
npm run ios          # expo start --ios
npm run android      # expo start --android
npm run web          # expo start --web
npm run export:web   # static web build into ./dist (gitignored)
```

### API base URL

The default base URL is the production Cloud Run service:

```
https://mini-score-1029850161653.us-east4.run.app
```

Override it with `EXPO_PUBLIC_API_BASE_URL` (see `.env.example`):

```bash
cp .env.example .env.local
# edit .env.local, e.g. EXPO_PUBLIC_API_BASE_URL=http://localhost:8080
npx expo start --clear
```

`EXPO_PUBLIC_*` variables are inlined into the JS bundle at build time, so
restart the dev server after changing them. The EAS build profiles in
`eas.json` pin the production URL explicitly.

Other build-time configuration (see `.env.example`):

| Variable | Default | Purpose |
| --- | --- | --- |
| `EXPO_PUBLIC_WEBSITE_URL` | `https://mini-score.markenshop.dev` | Website opened by the footer link |
| `EXPO_PUBLIC_TIP_URL` | `https://ko-fi.com/markenshop` (never on iOS) | Creator tip page opened by the footer's `♥ Tip` pill in an in-app browser tab |

> The production Cloud Run service serves `/v1` (CORS enabled, ETag/304,
> gzip). For local backend work, copy `.env.example` to `.env.local` and point
> `EXPO_PUBLIC_API_BASE_URL` at your local service.

## Scripts

| Command | What it does |
| --- | --- |
| `npm start` | Start the Expo dev server |
| `npm run ios` / `android` / `web` | Start Expo targeting a platform |
| `npm run export:web` | `expo export --platform web --output-dir dist` |
| `npm run typecheck` | `tsc --noEmit` (TypeScript strict) |
| `npm test` | Jest (`jest-expo` preset) |
| `npm test -- --runInBand` | What CI runs |

## API contract

- `GET {base}/v1/nfl/{YYYY-MM-DD}` and `GET {base}/v1/mlb/{YYYY-MM-DD}`
- `200` JSON:

  ```json
  {
    "date": "2026-12-30",
    "league": "nfl",
    "games": [
      {
        "id": "401772123",
        "startTime": "2026-12-31T01:15:00Z",
        "away": { "abbr": "BAL", "score": 0 },
        "home": { "abbr": "CIN", "score": 0 },
        "status": "pre",
        "detail": "Thu, 8:15 PM"
      }
    ]
  }
  ```

- `games` is sorted by `startTime` and may be `[]`.
- `status` is one of `pre | live | final | delayed | postponed | canceled`.
- `detail` is display-ready text (e.g. `"Top 7th"`, `"Q3 8:15"`, `"Final"`,
  `"7:05 PM"`, `"Postponed"`). Scores are `0` for pre games.
- MLB games may include an optional `innings` line score:
  `{ "away": [0,0,0,0,0,0,0,0,0], "home": [0,1,2,0,2,0,0,2,0] }`.
  Index 0 is inning 1 and arrays may be longer than 9 for extra innings. It
  is omitted for NFL games and for MLB games without inning data (e.g.
  pre-game).
- NFL games that have started/finished may include an optional `quarters` line
  score:
  `{ "away": [10,6,7,13], "home": [7,0,3,0] }`.
  Index 0 is Q1; indices 4+ are overtime periods (index 4 = OT, 5 = 2OT, ...).
  It is omitted for pre-game NFL games and all MLB games, and never appears
  together with `innings`. The parser keeps valid `innings`/`quarters` as a
  fresh copy (dropping extra fields), ignores malformed values without failing
  the scoreboard, and preserves differing array lengths (the UI pads missing
  entries with `–`).
- Errors are `400`/`500` with `{"message": "..."}` (parsed best-effort).
- Responses carry a strong `ETag`, `Cache-Control`, and gzip. The app sends
  `If-None-Match: <etag>` and handles `304 Not Modified` with an empty body by
  reusing the cached snapshot. `ETag` is exposed through CORS.

### How the client uses it

1. **Hydrate first.** On launch and on every league/date change,
   `useScoreboard` reads the AsyncStorage snapshot for that key and seeds the
   TanStack Query cache with the snapshot's real `savedAt` as its update time.
   Cached scores render immediately with no loading flash; the query is only
   enabled after hydration finishes.
2. **Conditional refresh.** If the snapshot is older than the 15 s stale time
   (or missing), `fetchScoreboard` sends `Accept: application/json` plus
   `If-None-Match` when an ETag is cached.
3. **200** → payload is minimally validated (shape, status enum, league/date
   echo, finite scores), then `{ etag, board, savedAt }` is persisted to
   AsyncStorage under `miniscore:scoreboard:v1:{league}:{date}`.
4. **304** → the cached board is reused and `savedAt` is bumped (so "Updated
   0s ago" is accurate). If no cached board can be read when a 304 arrives, the
   client retries once without `If-None-Match`; a second 304 throws a friendly
   error.
5. **Errors** — network failures, a 10 s timeout (linked to TanStack's
   `AbortSignal`), non-2xx responses and malformed payloads all become an
   `ApiError` whose `message` is safe to display.
6. **Polling & focus** — `refetchInterval` is 30 s only when the board has a
   live game *and* `useAppActive()` reports the app is in the foreground.
   `useAppFocusBridge()` maps `AppState` changes to TanStack's `focusManager`,
   so returning to the app refetches stale boards. Query retries are disabled
   so failures surface quickly with a Retry button.

Query key: `['scoreboard', league, date]`.

### UI states

| State | What is shown |
| --- | --- |
| No snapshot, loading | Skeleton cards (`board-loading`) |
| Snapshot + failed refresh | Cached rows + `Offline — showing cached scores` banner |
| Initial failure, no snapshot | Friendly message + **Retry** button |
| No games | `No games on this date` |
| Any data | `Updated Xs ago` label, ticked every 15 s |

### Game row rules

- `pre`: abbreviations and `detail` only — scores are hidden.
- `live`: scores shown, leading score bold, red accent strip, red dot and red
  `detail` (e.g. `Q3 8:15`).
- `final`: scores shown, higher score bold; ties keep both equally weighted.
- `delayed` / `postponed` / `canceled`: muted surface and text, amber strip and
  amber `detail`; a leading score is never bolded.
- MLB games with `innings` render a compact line score under the team rows in
  the same card: a `1..N` header row above `away.abbr` / `home.abbr` run rows
  with `flex: 1` columns (no horizontal scroll; fits 9–15+ innings).
- NFL games with `quarters` replace the simple away/home team lines in the top
  row with a compact quarter table: a muted header (`1 2 3 4 F`; `OT`, `2OT`,
  ... for overtime) plus two team rows with the abbreviation, centered period
  points and the final total from `away.score` / `home.score` in the `F`
  column. The leading final is bold for live/final games, the trailing side is
  secondary, and warning statuses are muted. Cells use `flex: 1` so 4–6+
  period columns fit a 390 px card without horizontal overflow; the right-hand
  status column is unchanged. NFL pre-games without `quarters` keep the simple
  team lines.
- Accessibility label examples: `"BAL at CIN, 0 to 0, Final"`,
  `"BAL at CIN, 7:05 PM"` (pre), `"KC at BUF, 10 to 14, live, Q3 8:15"`, with
  an MLB line score:
  `"MIA at PHI, 0 to 7, Final, line score: MIA 0 0 0 0 0 0 0 0 0, PHI 0 1 2 0 2 0 0 2 0"`,
  and with NFL quarters:
  `"BAL at BUF, 10 to 36, Final, quarters: BAL 7 0 3 0, BUF 10 6 7 13"`.

### Dates

- "Today" is computed with `Intl.DateTimeFormat` in `America/New_York`
  (falling back to the device-local date if `Intl` time zone data is missing),
  captured when the screen mounts.
- Date keys are always `YYYY-MM-DD`. `src/lib/dates.ts` is pure: parsing is
  strict, and day arithmetic runs in UTC on an explicit civil date, so a device
  time zone can never shift a date across a day/month/year boundary.

## Project structure

```
mobile/
  App.tsx                     SafeAreaProvider + QueryClientProvider + StatusBar
  index.ts                    registerRootComponent
  app.json                    Expo config (name, slug, scheme, splash, bundle ids)
  eas.json                    development / preview / production build + submit
  jest.setup.ts               AsyncStorage in-memory mock for Jest
  src/
    config.ts                 API base URL, timeouts, polling/staleness constants
    theme.ts                  light/dark palettes, spacing, radii
    queryClient.ts            shared TanStack Query defaults
    api/
      types.ts                API types + minimal runtime payload validation
      cache.ts                AsyncStorage snapshot read/write/clear
      client.ts               fetchScoreboard (ETag, 304, timeout, errors)
    hooks/
      useScoreboard.ts        hydration + useQuery + polling policy
      useAppActive.ts         AppState -> focusManager bridge, foreground flag
      useNow.ts               15 s clock for the "Updated Xs ago" label
    lib/
      dates.ts                Eastern "today", date strip, month grid, formatting helpers
    components/
      LeagueTabs.tsx          NFL | MLB segmented control
      DateStrip.tsx           15-day horizontal strip, centred on today / the picked date
      DatePickerModal.tsx     month calendar modal for jumping to any date
      GameRow.tsx             one game row
      BoardState.tsx          skeleton, error, empty, offline banner, updated-ago
    screens/
      ScoreboardScreen.tsx    the single screen
    test/fixtures.ts          shared test builders (not bundled into the app)
  src/**/__tests__/           Jest tests
```

## Testing and typecheck

```bash
npm run typecheck
npm test -- --runInBand
```

- **Jest** with the `jest-expo` preset and React Native Testing Library v14
  (async `render`/`fireEvent`/`act`). `jest.setup.ts` swaps AsyncStorage for
  its official in-memory mock; tests never touch the live API or real storage.
- Coverage includes date helpers (Eastern today with injected instants, DST and
  year boundaries, strip generation, leap day, updated-ago formatting), cache
  read/write/clear/corruption, the API client (200 persistence, conditional
  request, 304 reuse, 304-without-cache retry, HTTP errors, malformed JSON and
  shape, network failure, timeout, abort, MLB `innings` and NFL `quarters`
  parsing/persistence and malformed-line-score tolerance), `GameRow` for every
  status plus 9-inning, extra-inning and padded line scores, NFL quarter
  tables (4-quarter final, overtime/2OT, padding, live, warning, pre-game),
  `DateStrip` selection/labels,
  `DatePickerModal` (month navigation, padding,
  selection, Today, close paths), month-grid/date helper tables, the
  polling/foreground policy, and `ScoreboardScreen` (loading skeleton, rows,
  empty state, error + Retry, cached + offline banner, hydration without a
  loading flash, NFL ↔ MLB switch, date selection, calendar jump to a date
  outside the strip + strip recentring, Today shortcuts, closing the calendar
  without picking, pull-to-refresh, 30 s live polling and background pausing,
  and NFL quarter tables alongside MLB inning grids).
- **Web export check:** `npm run export:web` must succeed and emit `dist/`
  (gitignored; delete it afterwards if you like).

CI runs `npm ci`, `npm run typecheck`, and `npm test -- --runInBand` in a
`mobile` job alongside the Go checks. Mobile is not built or deployed by CI.

## Building and submitting with EAS

No Expo project ID is committed; local development (`npx expo start`) does not
need one. **Run `eas init` once before your first build** to create/link the
EAS project and write `extra.eas.projectId` into `app.json` (commit that ID).

```bash
npm install --global eas-cli
eas login
cd mobile
eas init                       # once: links the project, adds extra.eas.projectId
```

`eas.json` defines three profiles:

| Profile | Purpose |
| --- | --- |
| `development` | Internal development client (`developmentClient: true`, internal distribution) |
| `preview` | Internal distribution build; Android produces an APK (`android.buildType: "apk"`) |
| `production` | Store builds with `autoIncrement: true` (remote app version source) |

```bash
# Development client
eas build --profile development --platform ios
eas build --profile development --platform android

# Preview builds for testers (internal distribution; Android APK)
eas build --profile preview --platform android
eas build --profile preview --platform ios

# Production builds
eas build --profile production --platform all

# Submit the latest production builds
eas submit --profile production --platform ios
eas submit --profile production --platform android
```

Notes:

- `eas submit` needs store credentials configured in your Expo account or
  supplied interactively/with `eas credentials`; no credentials or secrets live
  in this repository.
- `android.package` and `ios.bundleIdentifier` are both `com.miniscore.app`
  (the Android package is permanent once uploaded to Play).
- `assets/` holds the Mini Score icon, adaptive icon layers, splash mark, and
  favicon; store listing graphics and screenshots live in `store/assets/`.
  The icon borrows the MarkenShop theme (markenshop.dev): a gold-foil `MS`
  monogram (Barlow Condensed Black Italic, SIL OFL) on a warm charcoal
  (`#27251F`) gradient. The adaptive icon layers, monochrome layer, splash
  mark, favicon, store icon, and feature graphic all use the same mark and
  palette.
- `expo-splash-screen` is configured as a config plugin in `app.json` with the
  charcoal `#27251F` splash background (same in light and dark modes).

### Local signed Android release (no EAS account needed)

For a reproducible signed App Bundle (Play upload) and APK built on this
machine, see [`RELEASE.md`](RELEASE.md). In short:

```bash
./scripts/build-android-release.sh
# with MINI_SCORE_KEYSTORE_FILE / MINI_SCORE_KEYSTORE_PASSWORD / MINI_SCORE_KEY_ALIAS
# / MINI_SCORE_KEY_PASSWORD set in the environment
```

The upload keystore lives outside the repo (`~/.config/mini-score-release/`),
never commit it. The script runs a clean prebuild, injects release signing from
those environment variables, and writes `builds/mini-score-<version>.aab` and
`builds/mini-score-<version>.apk`. Store listing copy, privacy policy, and
assets are in [`store/`](store/).

## Design decisions and current limits

- **One screen, local state.** League and date selection are `useState` in
  `ScoreboardScreen`; no navigation library is needed.
- **Calm, dense visuals.** Warm paper background / deep ink dark background,
  pine-green accent, vermilion live accent, amber warnings. Team rows are
  compact cards with a thin status strip and a right-hand detail column.
- **Minimal dependencies.** Expo SDK 58, React Native 0.88, React 19.3,
  `@tanstack/react-query`, AsyncStorage, `react-native-safe-area-context`,
  `expo-status-bar`, `expo-splash-screen` (splash plugin), plus the web runtime
  (`react-dom`, `react-native-web`, `@expo/metro-runtime`).
- **No scheduled background work.** Polling only happens while the app is open
  in the foreground with a live game on screen.
- **"Today" is fixed at mount.** If the app is left open across midnight in
  America/New_York, the strip still marks the previous day as Today until the
  app is relaunched.
- **No auth, no favorites, no settings, no chat, no notifications or home
  screen widgets yet.** Scores are fetched anonymously and cached per
  league/date; there is no offline queue or mutation of any kind.
- **Not deployed by CI.** The Go service and scheduler deploy as before; the
  mobile app ships through EAS when you choose to build it.
