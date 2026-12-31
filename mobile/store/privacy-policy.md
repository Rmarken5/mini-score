# Mini Score Privacy Policy

**Effective date:** December 30, 2026

**Published at:** <https://mini-score.markenshop.dev/privacy>
(served by the Mini Score service from
`service/internal/rest/http/handlers/templates/privacy.gotmpl`; keep the two
copies in sync).

Mini Score is a simple scoreboard app for NFL and MLB scores. It is built to
collect as little as possible.

## What the app collects

- No accounts, names, email addresses, phone numbers, contacts, location,
  photos, or advertising identifiers.
- No analytics, crash-reporting, advertising SDKs, or third-party trackers.
- No personal data is sold or shared.

## Network requests

The app requests scoreboards over HTTPS from the Mini Score service at
`https://mini-score-1029850161653.us-east4.run.app` (the public site is
`https://mini-score.markenshop.dev`), hosted on Google Cloud (Cloud Run). Like any web service, the hosting provider may process standard
request logs (IP address, user agent, requested path, timestamp) to operate and
secure the service. Those logs are used only for that purpose and are not used
to identify or track users across apps or websites.

## Sharing

Mini Score does not sell, rent, or share personal data with third parties. The
app contains no analytics, crash-reporting, advertising SDKs, or third-party
trackers.

## Data stored on your device

The app keeps the scoreboards it has most recently fetched, plus HTTP cache
validators (ETags), in local app storage on your device. This lets the app show
scores instantly on launch and briefly offline. It stays on your device and is
removed when you uninstall the app.

## Children

Mini Score is a general-audience sports scoreboard and does not knowingly
collect information from anyone, including children under 13.

## Changes

If this policy changes, the updated policy will be posted at this URL with a
new effective date.

## Contact

Questions about this policy: open an issue at
`https://github.com/Rmarken5/mini-score/issues` or use the developer contact
details on the Google Play listing.
