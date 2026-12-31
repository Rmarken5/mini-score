# Google Play Console setup — Mini Score

A click-by-click runbook for publishing Mini Score 1.0.0 (versionCode 4,
package `com.miniscore.app`, targetSdk 36) on Google Play. Copy for every form
is in [`listing.md`](listing.md); graphics are in [`assets/`](assets/); the
privacy policy is live at <https://mini-score.markenshop.dev/privacy>.

Checked against Play Console Help in December 2026. Google changes these forms
from time to time — if a label differs slightly, pick the matching answer below.

---

## 0. One-time developer account setup (only you can do this)

- **Google Account + registration:** <https://play.google.com/console> — accept the
  Developer Distribution Agreement and pay the **US$25 one-time fee** (credit/debit
  card, no prepaid cards). You must be 18+.
- **Account type:**
  - **Personal** — legal name, address, contact email/phone, developer email + trader
    status. Verification needs a government photo ID (and proof of address if the
    payments profile is not already verified), plus device verification in the Play
    Console app for accounts that need it.
  - **Organisation** — needs a **D-U-N-S number** (free from Dun & Bradstreet, can take
    up to 30 days), organisation registration document, and an authorised
    representative's photo ID; also website and phone verification.
  - **The big difference for launch timing:** personal accounts created after
    **13 November 2023** must run a **closed test with at least 12 testers opted in
    continuously for 14 days** before they can apply for production access (see
    step 6). Organisation accounts are exempt from that rule.
- **Developer profile shown on Play:** developer name (e.g. "MarkenShop"), developer
  email, and trader status (required in the EEA/UK).
- **Payments profile:** only needed for paid apps / in-app purchases — Mini Score is
  free with no IAP, so nothing to sell.

## 1. Create the app

| Field | Answer |
| --- | --- |
| App name | `Mini Score` (the store title `Mini Score: Just Scores` is set later) |
| Default language | English (United States) |
| App or game | App |
| Free or paid | Free |
| Declarations | Tick both (Play policies; US export laws — the app only uses standard HTTPS encryption, which is exempt) |

`com.miniscore.app` becomes permanent when the **first AAB is uploaded** — do not
change `android.package` afterwards.

## 2. Store listing (Grow → Store presence → Main store listing)

Paste from [`listing.md`](listing.md):

| Field | Value / file |
| --- | --- |
| App name (≤30) | `Mini Score: Just Scores` |
| Short description (≤80) | from `listing.md` |
| Full description (≤4000) | from `listing.md` |
| App icon | `assets/icon-512.png` (512×512 PNG) |
| Feature graphic | `assets/feature-graphic.png` (1024×500, 24-bit, no alpha) |
| Phone screenshots | `assets/phone-01-nfl-quarters.png` … `phone-04-dark.png` (4 × 1080×1920, 24-bit) |
| Tablet screenshots | optional — add 7"/10" captures only if you want tablet distribution |

**Store settings** (same page):

- **App category:** Sports
- **Tags:** Sports / Scores / Football / Baseball (pick what the picker offers)
- **Contact details:** developer email, website
  `https://mini-score.markenshop.dev` (phone optional)
- **External marketing:** opt in only if you want Google to feature the app in
  marketing — not required.

The full description already carries the "not affiliated with the NFL or MLB"
disclaimer; keep that. Do not use NFL/MLB logos or marks in any listing asset.

## 3. App content (Policy and programs → App content)

Complete every item Play lists under "Needs attention". The answers for Mini
Score:

| Declaration | Answer |
| --- | --- |
| **Privacy policy** | `https://mini-score.markenshop.dev/privacy` |
| **Ads** | No, my app does not contain ads |
| **App access** | All functionality in my app is available without special access (no login) |
| **Content rating** | Start questionnaire → category: Sports if offered, otherwise "All other app types" → answer **No** to every violence, sexuality, nudity, language, drugs, gambling, user-generated content, and location-sharing question → submit. Expected result: **Everyone / PEGI 3 / ESRB E** |
| **Target audience and content** | Select age groups **13–15, 16–17, 18+** (i.e. 13+); the app is **not** designed for children under 13 → no Families policy requirements |
| **Data safety** | "Does your app collect or share any required user data types?" → **No**; leave every data type unchecked. If asked about encryption, answer **Yes** (the app only talks HTTPS). No accounts, so no data-deletion mechanism is needed. No ads/analytics/crash SDKs are bundled. The optional Ko-fi tip opens an external page in a browser tab; the app itself sends nothing to Ko-fi |
| **Government apps** | No |
| **Financial features** | Select **"My app doesn't provide any financial features"**. The optional `♥ Tip the developer` pill opens the external Ko-fi page; a direct creator tip where 100% goes to the developer and the user gets no digital content or service in return is a peer-to-peer payment — not an in-app purchase and not a financial feature |
| **Health apps** | No |
| **News / COVID / others** | Not applicable / No |
| **Permissions declaration** | None needed — the release manifest requests only `INTERNET` |

Data safety must be completed even though the app collects nothing.

## 4. App signing

- Test and release → **Setup → App signing** → enroll in **Play App Signing**
  (the default for new apps). Google holds the app signing key; the keystore at
  `~/.config/mini-score-release/upload-keystore.jks` (alias `upload`, certificate
  SHA-256 `6D:B2:B6:A8:…:71:8D:1D:73`) is the **upload key**. Keep it backed up,
  never commit it.
- Every upload must use the same upload key and a **higher `versionCode`** than the
  previous upload (it cannot be reused or lowered).

## 5. Internal testing (fastest way onto your own phone)

1. Test and release → Testing → **Internal testing** → Create new release.
2. Upload the signed bundle `mini-score-1.0.0-4.aab` (versionCode 4).
3. Release notes: paste the 1.0.0 notes from `listing.md`.
4. Testers → create an email list containing your Google account email, save.
5. Copy the **opt-in link**, open it on the phone, accept, then install from Play.
6. Uninstall the debug-signed 1.0.1–1.0.3 sideload first if it is still there
   (different signature). The Play build is signed by Google, so this also avoids
   the "App not installed" sideload failure.

## 6. Closed testing → production (required for new personal accounts)

Skip straight to step 7 if yours is an organisation account or a personal account
created on/before 13 November 2023.

1. Test and release → Testing → **Closed testing** → Create track → add at least
   **12 testers** (emails or a Google Group), create a release from the same or a
   newer AAB, and share the opt-in link with them.
2. Every tester must **opt in** (not just be on the list) and stay opted in for
   **14 consecutive days**. An opt-out resets that tester's clock. Internal-testing
   testers do not count for this.
3. Keep an eye on engagement — Google may ask for more testing if testers barely
   opened the app.
4. When 12+ testers have been opted in for 14 days: **Dashboard → Apply for
   production**. Answer the three sections (about your closed test, about the app,
   about production readiness) and submit. Review usually takes **7 days or less**.

## 7. Production release

1. Test and release → **Production** → Create release (or promote the closed-track
   bundle) using `mini-score-1.0.0-4.aab` / latest AAB with a new `versionCode`.
2. Confirm countries/regions (all countries is fine for a free sports scoreboard).
3. Review and roll out. First review is typically a few days.

## Already prepared in this repo

- Signed AAB + APK: `mobile/scripts/build-android-release.sh` → `builds/mini-score-<version>.aab/.apk`
  (release signed, only `INTERNET` + internal permission, targetSdk 36, minSdk 24).
- Store text + release notes + Play Console answers: [`listing.md`](listing.md).
- Graphics: [`assets/`](assets/) — icon-512, feature graphic, four 1080×1920 screenshots.
- Privacy policy: live at `https://mini-score.markenshop.dev/privacy`
  (source `service/internal/rest/http/handlers/templates/privacy.gotmpl`; copy in
  [`privacy-policy.md`](privacy-policy.md)).
- Keystore runbook and rebuild steps: [`../RELEASE.md`](../RELEASE.md).

## Quick sanity checks before you submit

- [ ] The app name / short description do not use NFL/MLB marks or imply affiliation.
- [ ] Privacy policy URL opens logged-out in a private window over HTTPS.
- [ ] Uploaded AAB is the signed release bundle (not the debug APK) with `versionCode` ≥ 4.
- [ ] Icon, feature graphic, and screenshots match the current app UI.
- [ ] Data safety says no data collected/shared; content rating is completed.
- [ ] Financial features declaration is completed; in-app purchases = No, and the
      Ko-fi tip is described as a direct creator tip with no digital perks.
- [ ] Test your own install from the internal-testing opt-in link on a device.
