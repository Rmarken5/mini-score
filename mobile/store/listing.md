# Google Play listing — Mini Score

> Step-by-step Play Console setup (account, app content, testing tracks,
> production) is in [`PLAY_CONSOLE.md`](PLAY_CONSOLE.md).

## App identity

| Field | Value |
| --- | --- |
| App name | Mini Score |
| Package | `com.miniscore.app` (permanent once uploaded — change in `app.json` before first upload if you want another namespace) |
| Version | 1.0.0 (versionCode 4) |
| Category | Sports |
| Pricing | Free |
| Ads | No |
| In-app purchases | No (optional Ko-fi tip button; no digital perks or content unlocked) |
| Contains user-generated content | No |

## Store listing text

**Title (max 30 chars):**

```
Mini Score: Just Scores
```

**Short description (max 80 chars):**

```
Simple NFL and MLB scoreboards. No accounts, no noise — just scores.
```

**Full description (max 4000 chars):**

```
Mini Score is a deliberately simple scoreboard for people who only want scores.

NFL
• Quarter-by-quarter line scores with a final column, including overtime
• Live games update while you watch, with a live indicator and game clock
• Pre-game matchups show the kickoff time

MLB
• Inning-by-inning line scores for every game
• Final and live totals, status, and current inning
• Jump to any date in seconds with the month calendar

SMALL ON PURPOSE
• NFL and MLB tabs, a 15-day date strip, a calendar, and one list of games
• Light and dark themes that follow your phone
• Opens instantly from a small on-device cache; unchanged scores cost almost no data
• No accounts. No favorites. No settings. No ads. No tracking.
• A footer link opens the Mini Score website in your browser
• An optional tip button opens Ko-fi in an in-app browser tab — nothing is unlocked in return

Scores are provided for personal, informational use and may be delayed.
Not affiliated with or endorsed by the National Football League or Major League Baseball.
```

**Release notes (max 500 chars) for 1.0.0:**

```
First release. NFL quarter-by-quarter line scores with a final column, MLB inning-by-inning line scores, a 15-day date strip plus month calendar, live polling, light and dark themes, and a website link. Includes an optional tip button that opens Ko-fi in an in-app browser tab — nothing is unlocked in return. Just scores: no accounts, no ads, no tracking.
```

## Graphics (in `mobile/store/assets/`)

| Asset | File | Requirements |
| --- | --- | --- |
| App icon | `icon-512.png` | 512×512 PNG |
| Feature graphic | `feature-graphic.png` | 1024×500, 24-bit PNG (no alpha) |
| Phone screenshots | `phone-01-nfl-quarters.png`, `phone-02-mlb-innings.png`, `phone-03-calendar.png`, `phone-04-dark.png` | 1080×1920, 24-bit PNG (4 of 8 allowed) |

Screenshots were captured from the real app UI (web build, same React Native
code) at 1080×1920. Replace them with on-device captures if Play flags them.

## Play Console answers (recommended)

- **App access:** all functionality is available without login — "No special
  access".
- **Ads:** No ads.
- **Data safety:** No data collected, no data shared; data is encrypted in
  transit (HTTPS). The app has no accounts, analytics, ads, or tracking SDKs.
  Cached scoreboards stay on-device and are deleted on uninstall. Confirm the
  current Play Console definitions before submitting.
- **Content rating questionnaire:** Sports app; no violence, sexuality,
  profanity, drugs, gambling, or user-generated content → expect Everyone /
  PEGI 3.
- **Target audience:** 13+ (avoids Families-policy requirements; content is
  suitable for general audiences).
- **Government app / health features:** No.
- **Financial features:** "My app doesn't provide any financial features." The
  optional Ko-fi tip is an external peer-to-peer creator tip (100% to the
  developer, no digital content or service in return) — not an in-app purchase.
- **Privacy policy URL:** `https://mini-score.markenshop.dev/privacy`
  (public HTML page served by the Mini Score service; source in
  `service/internal/rest/http/handlers/templates/privacy.gotmpl`, copy in
  `mobile/store/privacy-policy.md`).
- **Developer contact:** your email, website `https://mini-score.markenshop.dev`, and
  `https://github.com/Rmarken5/mini-score/issues`.
- **App signing:** enroll in Play App Signing; upload `mini-score-1.0.0-4.aab`
  (versionCode 4) signed with the upload key.

## Tip button

A "♥ Tip the developer" pill in the footer opens the creator's Ko-fi page
(`https://ko-fi.com/markenshop`, overridable with `EXPO_PUBLIC_TIP_URL`) in an
in-app browser tab (Chrome Custom Tabs on Android); it is never shown on iOS.
On Google Play, keep it a direct, optional creator tip where 100% goes to you
and the user gets no digital content, service, badge, or other benefit in
return. Do not describe it as a charitable donation.
