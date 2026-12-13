# Muse public-group pilot

The intake accepts original public Facebook posts, not model-authored vacancies.
It uses the existing Facebook raw-post store, hiring extractor and canonical save
pipeline. It does not call Apify, fetch Facebook, fetch media, perform OCR, create
Muse tasks, or expose write tools on the anonymous MCP server.

## Setup

1. In Team workspace > Facebook sources, register and enable both groups:
   - `https://www.facebook.com/groups/findwebdeveloperbd/`
   - `https://www.facebook.com/groups/CSEJobBangladesh/`
2. Under **Muse and external intake**, select those two sources, set a small daily
   limit (100 posts is the default pilot allowance), and confirm they are public.
   Creating the key switches those sources to external collection, pausing Apify.
3. Copy the one-time key from the password field into Muse's secure credential
   store. Do not put it in a board, prompt, document, URL or Git. It expires after
   30 days. Create a replacement and revoke the old key to rotate it.
4. Give Muse the prompt at `/muse-hireme-pilot.txt`. Its API specification is at
   `/api/v1/integrations/social-posts/openapi.json`. This is an API connector,
   not an MCP write endpoint. The public MCP remains read-only.
5. Run the two-group pilot manually first. Check real post IDs, receipt outcomes
   and HireMe jobs before enabling a daily task in `Asia/Dhaka`. No schedule is
   created by this feature. Existing Muse permissions may require user approval.

## Contract

Use `Authorization: Bearer <intake-key>` and `application/json`, without content
encoding. Keys have their own authentication table and can only access intake
sources and their own receipts. Ordinary user/moderator API keys and cookies do
not authenticate intake. Admin key-management routes require a team-admin browser
session, never an intake key. Database stores only the key hash and display prefix.
Deleting the issuing account deletes its integration keys and receipts, including
queued intake content. Already stored canonical jobs and Facebook posts remain
under their existing lifecycle rules.

- `GET /api/v1/integrations/social-posts/sources`: authoritative source IDs, URLs,
  enabled/method flags and limits.
- `POST /api/v1/integrations/social-posts`: queue 1-20 posts, maximum request
  450,000 bytes and 20,000 UTF-8 bytes per original text. All validation/source
  authorization precedes writes; an invalid batch is rejected in full.
- `GET /api/v1/integrations/social-posts/batches/{id}`: owned durable receipt.

`schema_version` is 1. `client_batch_id` is a stable 1-100 character identifier
using letters, digits, `.`, `_`, `:`, or `-`. Post fields are `source_id`, `post_id`,
`url`, `raw_text`, `posted_at` (exact RFC3339 time or null), `observed_at` (actual
RFC3339 collection time, within the previous seven days), and `visibility: public`.
Only canonical Facebook group post/permalink URLs matching the registered group's
identifier are accepted. Resolve share links and group-name/numeric aliases before
submission; never guess their equivalence. Unknown JSON fields are rejected.

The same key + client batch ID + normalized payload returns the existing receipt;
different content under that ID returns 409. Cross-batch identical post content
returns a `duplicate` item with `duplicate_of` naming the original batch. A receipt
owned by a different key is not readable. Daily allowance includes every post in
new batches, including duplicates; identical-batch retries do not spend it again.
Concurrent budget checks are serialized in PostgreSQL. Request throttles add
120/minute per IP and 60/minute per integration across intake operations. Their
shared Redis limiter can fail open; the database daily-volume cap fails closed.

HTTP202 means durable acceptance, never publication. Poll every 30 seconds for up
to ten minutes; retain pending receipts for the next run. Worker cron runs every
two minutes, at most ten items or five minutes per run, with a two-minute item
deadline and at most three attempts. PostgreSQL worker locking and expiring leases
handle overlap/crashes. Source/key state is checked before extraction and again
before saving; revocation cannot undo work already saved.

Statuses: `queued`, `processing`, `processed`, `duplicate`, `rejected`,
`needs_review`, `failed`. `jobs_saved` counts canonical records accepted by the
pipeline, including upserts; it is not a new-job count or search-index visibility
guarantee. Processed with zero jobs means no hiring vacancy extracted. Image-only
posts and changed known post text require review; they do not auto-rewrite existing
roles. Review details remain in the original board/post and stored intake content.
The API always reports `coverage_complete: false`: receipt success cannot certify
Facebook feed completeness and never advances the Apify coverage cursor. Failures
or empty collections never soft-close existing jobs.

On timeouts/5xx resend the identical durable batch ID and body with bounded
backoff. On 429 respect Retry-After and stop if the daily allowance is exhausted.
On 401/403 pause and correct credentials/source configuration. Do not retry invalid
400/413/415 payloads unchanged. Failed final attempts need administrator review;
unchanged content is deduplicated rather than buying endless extraction retries.

Key creation asserts an administrator verified group visibility. The server cannot
prove Facebook group privacy from text supplied by an agent. If visibility changes,
disable the source and stop sending content. Private posts are outside this pilot.
No Facebook passwords or cookies are sent to HireMe. The existing configured server
model still classifies/enriches new posts; Muse app tokens do not pay those calls.

## Acceptance evidence

Use isolated integration tests for malformed/unauthorized input, exact and
cross-batch retries, simultaneous daily-budget claims, receipt ownership,
revocation/expiry, multi-role saves, non-jobs, unreadable content and changed posts.
Never insert synthetic test vacancies into production. Live smoke tests may replay
an already stored real post and verify no extra canonical job is added. Do not mark
the Muse workflow verified until a real user's connector and scheduled collection
have completed successfully.
