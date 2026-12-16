> Current operation: Facebook API/Apify scraping is retired. Museboard pushes posts
> through external intake. The scraper command is a no-op; the historical Apify
> setup below is retained only as implementation history and cannot enable scraping.

# Facebook group job collection

Admins manage groups under **Team workspace → Facebook groups**. Add a group
name and its `https://www.facebook.com/groups/<name-or-id>/` URL. Tracking
parameters are removed and mobile URLs normalized. Duplicate URLs are rejected;
Pause/Enable retains collection history. Migration 0221 seeds `findwebdeveloperbd`.
The existing team admin boundary excludes signed-out users, ordinary accounts
and reviewers. The Apify credential is never returned to the browser.

## Collection

`ingest facebook` reads enabled groups from `facebook_group_sources`. The school
deployment's existing five-minute collection selector includes Facebook in its
provider rotation. Each group has an atomic reservation and a minimum interval
between attempts, including failures. Concurrent workers cannot start duplicate
paid attempts within that interval.

The worker starts `apify/facebook-groups-scraper` once per public group, with a
spending ceiling and a remote timeout. Paid starts are never automatically retried.
It polls the same run and reads a bounded dataset. Private/login-blocked groups,
malformed output, unverified empty datasets and vendor failures appear in status.
There is no Facebook-cookie or private-group integration.

The initial lookback is seven days. Complete runs subsequently overlap the last
collection boundary by two hours. This is not exhaustive historical coverage:
late moderator approvals and edits outside the window can be missed. A post or
spending cap reports incomplete coverage and does not advance the boundary.
Increase the post/spending limits deliberately to catch up. A crashed worker's
reservation lasts until the normal interval; run IDs, when obtained, aid recovery.

Raw text, timestamps, attachments and run provenance are stored before extraction.
Existing extraction machinery classifies posts into zero, one or several jobs,
with Facebook-specific Bangla/English, job-seeker, service-advertisement and paid
project instructions. A generic request to contact an expert is not a vacancy without clear hiring intent or a concrete work task. No English-only keyword gate is used. Content hashes cache
unchanged results, including non-vacancies. Title/employer-based role IDs survive
model output reordering. A changed title/employer can create a new identity; the
collector does not infer that the previous role closed.

Usable attachment OCR is included. Generic accessibility descriptions such as
“May be a graphic of text” are not OCR. Posts without usable text are retained
and counted for manual review. Full image OCR and all comments are not collected;
application links mentioned only in comments may require opening the source post.

Jobs use source `facebook` and the original post URL, passing through existing
normalization, canonical persistence, enrichment and search queues, team review
and curriculum matching. The collector sends no notifications itself and does
not overwrite human review decisions. Facebook bypasses the complete-board stale
sweep. Liveness excludes post permalinks from job availability probes and uses
the existing 45-day age-based expiry fallback, as for Telegram. This is an expiry
policy, not evidence that a role was filled.

## Configuration

Use the existing `APIFY_TOKEN` in backend and tools environments. Extraction also
needs tools-side `LLM_BASE_URL`, `LLM_API_KEY` and `LLM_MODEL`. Never put tokens or
Facebook session cookies in group URLs.

| Variable | Default | Accepted values |
| --- | --- | --- |
| `FACEBOOK_APIFY_MAX_POSTS` | 50 | 1–500 |
| `FACEBOOK_APIFY_MAX_CHARGE_USD` | 0.50 | 0.01–5.00 |
| `FACEBOOK_GROUP_INTERVAL_HOURS` | 6 | 6–168 |

Limits apply per group run. Total spend scales with enabled groups, attempts and
repeated results; database deduplication does not refund retrieval charges. LLM
usage is separate. Invalid configuration refuses collection. Admin status shows
readiness, limits, attempt/success times, jobs, posts, unreadable counts, errors
and an Apify run link. A successful vendor run does not establish complete coverage.

## Release order

1. Back up the database and apply migration 0221 through the existing migration
   runner before deploying the new code or selector.
2. Build/release backend, frontend and tools from the reviewed commit. Install
   the updated `next-collection.py` and enabled-provider policy through the school
   deployment workflow. No additional cron entry is needed.
3. Verify admin permissions, duplicate rejection, Pause/Enable and safe readiness
   metadata. Run `ingest facebook`; check job provenance, saved counts, errors,
   search-outbox drain and curriculum matching.
4. Check subsequent scheduled runs, actual spending, duplicate suppression and
   paused groups. Track PR, merge, deployment and live verification separately.

Pause groups or remove `facebook` from the enabled-provider policy to stop
collection while retaining jobs/history.

References: [actor](https://apify.com/apify/facebook-groups-scraper),
[input](https://apify.com/apify/facebook-groups-scraper/input-schema),
[pricing](https://apify.com/apify/facebook-groups-scraper/pricing),
[run API](https://docs.apify.com/api/v2/actors-runs-post).
Public visibility and vendor access do not establish Meta permission for automated
collection; see [Meta's explanation](https://about.fb.com/news/2021/04/how-we-combat-scraping/).
