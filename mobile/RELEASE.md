# Mini Score — release runbook (Android)

Current store build: **Mini Score 1.0.0** (versionCode `4`), package
`com.miniscore.app`, minSdk 24 (Android 7.0), targetSdk 36, arm64-v8a +
armeabi-v7a. iOS is prepared in code (`bundleIdentifier: com.miniscore.app`)
but needs an Apple Developer account + EAS/macOS build before release.

## What is ready

- [x] Branded app icon, adaptive icon (foreground/background/monochrome), splash
      mark, and favicon in `mobile/assets/`. The mark follows the MarkenShop
      theme (markenshop.dev): a gold-foil `MS` monogram (Barlow Condensed Black
      Italic, SIL OFL) on a warm charcoal `#27251F` gradient. Store icon and
      feature graphic in `mobile/store/assets/` use the same mark and palette.
- [x] Unnecessary permissions blocked in `app.json`: storage read/write,
      `SYSTEM_ALERT_WINDOW`, `VIBRATE` (release manifest keeps only `INTERNET`).
- [x] Release signing: upload keystore generated **outside the repo** at
      `~/.config/mini-score-release/upload-keystore.jks` (alias `upload`,
      PKCS12, RSA 4096, valid until 2054). Credentials in
      `~/.config/mini-score-release/keystore.properties` (chmod 600).
      Certificate SHA-256:
      `6D:B2:B6:A8:FA:86:09:2B:94:90:8A:13:A1:8C:8F:10:BD:E5:FF:90:EA:DA:30:DA:9A:46:51:FE:71:8D:1D:73`.
- [x] Reproducible signed build script: `mobile/scripts/build-android-release.sh`
      → `builds/mini-score-1.0.0.aab` (Play upload) and
      `builds/mini-score-1.0.0.apk` (sideload/QA).
- [x] Store listing copy, release notes, graphic assets, screenshots, privacy
      policy in `mobile/store/` (see `listing.md`).
- [x] Footer link to the live website; "♥ Tip the developer" pill opens the
      creator's Ko-fi page (`https://ko-fi.com/markenshop`, overridable with
      `EXPO_PUBLIC_TIP_URL`) in an in-app browser tab (Chrome Custom Tabs);
      never shown on iOS.
- [x] Tests/lint: 10 mobile suites / 218 tests, strict typecheck, expo-doctor,
      web export + headless browser checks.

> The keystore is the one thing you must not lose or commit. Back up
> `~/.config/mini-score-release/` somewhere secure. With Play App Signing
> enabled, Google holds the app signing key and this file is your upload key;
> if it is lost you can request an upload-key reset in Play Console.

## Rebuilding release artifacts

```sh
cd mobile
npm ci

MINI_SCORE_KEYSTORE_FILE="$HOME/.config/mini-score-release/upload-keystore.jks" \
MINI_SCORE_KEYSTORE_PASSWORD="$(grep '^storePassword=' "$HOME/.config/mini-score-release/keystore.properties" | cut -d= -f2-)" \
MINI_SCORE_KEY_ALIAS="$(grep '^keyAlias=' "$HOME/.config/mini-score-release/keystore.properties" | cut -d= -f2-)" \
MINI_SCORE_KEY_PASSWORD="$MINI_SCORE_KEYSTORE_PASSWORD" \
./scripts/build-android-release.sh
```

The script runs a clean `expo prebuild`, injects a release signing config that
reads the keystore from environment variables (nothing secret is written to the
repo), then runs Gradle `bundleRelease` + `assembleRelease`. Outputs land in
`mobile/builds/` (gitignored).

Bump versions in `mobile/app.json` (`expo.version` and
`expo.android.versionCode`) before each upload. Play requires a higher
`versionCode` for every new bundle.

> The debug-signed sideload builds (1.0.1–1.0.3) use the Android debug key, so
> they cannot be updated by a release-signed build. Uninstall the old app once
> before installing the release APK or the Play internal-testing build; user
> data is only the on-device score cache, so nothing is lost.

## Google Play upload checklist (needs your Play Console account)

The full click-by-click Play Console runbook (account setup, every App content
answer, testing tracks, production access) is in [`store/PLAY_CONSOLE.md`](store/PLAY_CONSOLE.md).

1. Create the app in Play Console: name "Mini Score", default language, free,
   category Sports. Package name `com.miniscore.app` becomes permanent on first
   upload.
2. Enroll in **Play App Signing** (upload key = the keystore above).
3. Upload `builds/mini-score-1.0.0.aab` to **Internal testing** first; add
   yourself as a tester and install through the Play link on the phone.
4. Store listing: copy from `store/listing.md`; upload `store/assets/icon-512.png`,
   `store/assets/feature-graphic.png`, and the four `phone-*.png` screenshots.
5. Privacy policy: paste `https://mini-score.markenshop.dev/privacy`
   (served by the service's `/privacy` page; copy in `store/privacy-policy.md`).
6. App content: Data safety (no data collected/shared), content rating
   (Everyone), target audience (13+), no ads. See `store/listing.md`.
7. Run a closed/open test track as required, then promote to production.
   Play requires targetSdk 36+ for new apps (this build targets 36) and a higher
   `versionCode` for every upload. Personal Play Console accounts created after
   13 Nov 2023 must run a closed test with at least 12 testers opted in
   continuously for 14 days before they can apply for production access
   (organisation accounts are exempt; internal testing does not count).

## iOS (not yet releasable from this machine)

- Code is cross-platform and passes the iOS Jest preset + `expo export --platform ios`
  + `expo prebuild --platform ios`; real-device QA still needs a Mac simulator
  or EAS build.
- Requires an Apple Developer Program membership, an App Store Connect record,
  and `eas init` / `eas build -p ios --profile production` / `eas submit`.
- External creator-tip links are not offered on iOS (`TIP_URL` is forced empty
  on iOS); outside the US storefront Apple requires in-app purchase for tips.

## Operational notes

- Website link uses the custom domain `https://mini-score.markenshop.dev` by
  default (`EXPO_PUBLIC_WEBSITE_URL` can override before building); the domain
  maps to the same Cloud Run service. The API base URL still defaults to
  `https://mini-score-1029850161653.us-east4.run.app`.
- Tip button: defaults to the Ko-fi page `https://ko-fi.com/markenshop`
  (`DEFAULT_TIP_URL` in `src/config.ts`); override with `EXPO_PUBLIC_TIP_URL`
  before building, or change the constant. Never shown on iOS. The pill opens
  the page in an in-app browser tab (Chrome Custom Tabs) and falls back to the
  system browser. Set the suggested amounts on the Ko-fi page itself (Settings
  → Payment; Ko-fi Free charges 0% on one-time tips, only payment-processor
  fees). Keep it a direct optional tip with 100% to you and no digital perks
  (Google Play peer-to-peer tip rule); do not call it a donation.
- Production NFL/MLB workers: the NFL scheduler VM was stopped for most of 2026
  and scores were backfilled with `service/cmd/nflbackfill`. Add an uptime
  check or move the scheduler off the single GCE VM so gaps are noticed early.
- Mobile is not yet wired into the backend deploy job; the `mobile` CI job runs
  typecheck + tests. A future `release` workflow could build signed artifacts
  with the keystore stored in repository secrets.
