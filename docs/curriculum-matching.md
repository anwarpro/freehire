# Curriculum matching and job badges

This feature covers editable curriculum mapping (Q02), manual badges (Q06) and
explainable automatic suggestions (M01) as one workflow. It is private to the
internal team at **Team workspace → Curriculum jobs**. Its original manual rules use job requirement
text, not a model, and does not send student messages or claim student eligibility.

## Approved editable defaults

The user approved these track groupings on 2026-11-06. The starter aliases are
editable rules, rather than a claim to reproduce a complete lesson syllabus.
All six tracks initially need one distinct matching skill; repeated aliases of
the same skill do not increase that count.

| Stable ID | Initial label | Starter skill groups |
| --- | --- | --- |
| `l1` | L1 · Frontend fundamentals | HTML, CSS, JavaScript, TypeScript, React, accessibility |
| `l2` | L2 · Backend development | Node.js, Express, databases, APIs, backend engineering |
| `python` | Python · Software engineering | Python, Django, FastAPI, Flask, testing |
| `ai-ml` | AI / ML | Machine learning, deep learning, ML frameworks, language models, computer vision |
| `data-analysis` | Data analysis | Data analysis, pandas/NumPy, BI tools, SQL, spreadsheets |
| `competitive-programming` | Competitive programming | Explicit competitive programming, ICPC/Codeforces, algorithms/data structures |

Tracks may overlap. For example Python and pandas can suggest both Python and
data analysis. Competitive programming is a skill signal and does not independently
prove suitability for a software engineering job.

Managers open **Edit curriculum mapping** to rename badges, change skills/aliases,
adjust the minimum distinct-skill count, disable tracks or add tracks. Rules use
one line per skill: `Skill name | alias, alias`. Existing track IDs cannot be
removed or renamed; disable a track to preserve history. There are at most 12
tracks, 30 skills per track and eight aliases per skill. Labels, skill names and
aliases are bounded. Alias commas/pipes are reserved for the editing format.

A changed mapping creates a new revision and audit snapshot, then starts a
bounded catalogue rebuild. Unchanged saves do not create revisions or rebuild.
Concurrent edits return 409; the UI preserves the draft until **Reload mapping
(discard draft)** explicitly replaces it. Managers can inspect the latest 30
mapping snapshots, including the initial defaults; older snapshots remain stored.

## Evidence and reviewer workflow

1. Filter **Curriculum jobs** by track, source, review state and active/closed
   posting state. Managers browse all public postings. Reviewers see current
   assignments only. The source menu reuses the existing source catalogue.
2. Open **Team review → Curriculum badges** from a result, assignment or public job
   page. Opening this panel refreshes that one job immediately, even while a
   background rebuild is still running.
3. Read the suggested tracks and evidence. Each matched skill includes the
   literal alias, an excerpt and its context: **Required**, **Preferred**, **Job
   title**, or **Mentioned; requirement strength unspecified**.
4. Keep or correct the selected tracks, add private curriculum notes, and save.
   **Select suggestions** copies the current suggestions into the draft; saving
   confirms the selected labels. An empty selection records a reviewed job with
   no relevant track. **Restore automatic suggestions** clears the human override.
5. Use **View curriculum history** to inspect the latest 100 snapshots with actor,
   selected IDs, rationale, review revision, mapping revision and time. Earlier
   events remain stored.

Aliases are literal words/phrases with Unicode boundaries, not regular expressions.
For example SQL does not match NoSQL. Explicit negative phrases such as “Python
is not required” are suppressed. Standard requirement/preference headings carry
their context to following lines; an unqualified mention never becomes a required
skill. The strongest observed context is retained once per skill. HTML is rendered
to plain text and evidence is displayed as escaped text. Matching examines at most
the first 50,000 description characters; longer descriptions carry a visible warning.

This is deterministic overlap matching, not full natural-language interpretation.
Complex alternatives, uncommon wording, seniority, salary, work authorization and
student experience require reviewer judgment. The original posting remains the
source of truth. A suggested badge is visibly unreviewed and is never presented
as approved student fit.

## Review preservation and privacy

Human labels override suggestions, including an explicit empty set. Automatic
refreshes update evidence without overwriting the human decision. A changed job
input or mapping revision marks an earlier review stale. Labels stay visible with
**evidence changed; review again**, and the reviewer can reconfirm/correct them.
Queued source changes also appear in the **Needs another review** filter.

Saving requires the loaded review revision, mapping revision and input hash.
If the job, mapping or review changed, 409 prevents stale evidence from being
approved. Saving a genuinely unchanged review adds no event. An automatic reset
and an explicit reviewed empty set are different states.

All `/team/curriculum*` routes require a session cookie, check current membership
and use `Cache-Control: private, no-store`. API keys, ordinary accounts and
anonymous callers cannot use them. Only managers edit mappings. Reviewers may
read/write evidence, notes and history only for their current assignments.
Reassignment and deactivation revoke that access. Private pasted jobs never
appear in the projection or team results. Closed public postings keep their
curriculum reviews. Curriculum labels and notes do not alter public job data,
public search documents, assignment notes or student records.

## Background processing and deployment

Apply additive migration `0216_curriculum_matching.sql` before updating app/tools.
It creates configuration/history, projection/review history, queue and scan-state
tables, plus a small job-write trigger. No catalogue-wide matching or backfill runs
inside the migration. Existing global managers can use the UI immediately after
migration and deployment.

The trigger queues new jobs, title/description edits, privacy changes and reopened
postings atomically with their writes. It therefore covers company careers,
BDJobs, LinkedIn, manual intake and other existing adapters without maintaining
separate ingestion hooks. A public-to-private change removes its projection.
Existing open public postings are seeded through bounded primary-key pages; older
closed postings can be computed when their team panel is opened or they reopen.

`cmd/curriculum-match` fairly alternates dirty entries and initial/revision seed
pages. It processes up to 2,000 jobs within a 75-second budget per run. A session
advisory lock and the host script's flock prevent duplicate worker runs. Per-job
transactions lock the job before reading configuration and updating the projection,
then remove the queue entry. An edit cannot be consumed without its matching input
being read. Retries are idempotent, cancelled passes resume safely, and human
review fields are never changed by this worker.

The tools image includes the binary. `match-curriculum.sh` runs every two minutes
and pauses during deployment; it uses its own lock so source collection can
continue. A normal initial pass can be started with:

```sh
sudo /opt/hero-jobs/match-curriculum.sh
```

Inspect `logs/curriculum.log` and the UI's mapping revision, initial-scan state,
processed-check count, last run and sanitized error. The count represents checks,
not a count of unique catalogue jobs. Matching is eventually consistent: projected
jobs appear during initial/revision backfill, and queued edits are flagged until
processed. Opening a review refreshes that job synchronously. Track filtering uses
an indexed persisted projection, not a scan or filter of only the current page.
The API performs no full catalogue count.

The [internal API reference](API.internal.md#curriculum-matching) documents the
seven routes. See the [deployment procedure](../ops/hero-jobs/README.md). Rollback
can retain all additive tables and review history; disable the new matching cron
when restoring tools that lack its binary. Pending writes can be drained after a
forward deployment.

## Validation and remaining workflows

Tests exercise literal aliases, negation, qualifiers, distinct-skill thresholds,
long evidence excerpts, disabled tracks, database queue/seed behavior, concurrent
source edits, reopening, privacy removal, reviewer corrections, explicit no-fit,
reset, mapping rebuilds, conflicting saves, audit and membership boundaries.
UI tests cover filtering/pagination, manager editing, draft preservation, worker
progress and revoked access. Desktop/mobile QA uses synthetic local fixtures;
production rollout and initial matching are a separate deployment step.

Student profiles, job–student links, notification tracking, student suitability
suggestions and the job discussion bot remain separate later workflows. This
feature makes no model calls and sends no messages.


## Full syllabus AI analysis and automatic levels

Admins can open **Analyze a full curriculum** in Curriculum jobs, select or name
an admin-owned level, enter a batch/version, and paste plain text or the course
JSON export (`data → milestone → module → unit`). A settled paste automatically
saves a draft. The browser requests one analysis start; the server continues the
bounded analysis in the background, even if the panel closes. Progress is durable
per section. After a restart, **Resume saved analysis** reclaims an expired lease
without repeating completed sections. Retry is explicit after a failed section.

The input limit is 3 MiB. Course exports preserve all instructional names and
post/instruction bodies while excluding internal IDs and media/account metadata
from model input. The original source remains available only to admins. Long
normalized text is split into at most 20 sections of 18,000 Unicode characters.
Each call has the shared model timeout and a 10,000-token generation ceiling.
There are at most four new drafts per admin per rolling day, 40 claimed attempts
per draft, and a 35-minute background-run deadline. Identical source/name/level/
batch/model/prompt submissions reuse the draft, including at the daily ceiling.

AI produces canonical skill names, aliases, specific subtopics, supported taught
depth and literal source excerpts. Every excerpt is checked against the supplied
section. Admins can correct/remove/add skills and inspect their source before
publishing. Depth describes instructional coverage, not student proficiency.
Marketing summaries alone are not sufficient evidence of a taught technology.
Private curriculum exports and their detailed assessments stay outside the repository.

**Publish curriculum and refresh job levels** writes the profile and mapping
history and queues the existing catalogue rebuild atomically. Failed/unpublished
drafts never replace active mappings. A stable level has one currently published
profile; batch versions remain separately stored and are never unioned implicitly.
Re-publishing an older version is an explicit admin action. Source/model results
remain separate from admin corrections recorded in mapping snapshots.

The `coverage-v1` launch policy is conservative: at least two explicit required
technical skills, all covered at practiced/applied depth, no unresolved requirement
clauses, and no truncated posting. Shared skill canonicalization recognizes
synonyms; curriculum-specific aliases remain supported. Simple alternatives are
accepted when one is covered; complex mixed alternatives require review. Preferred
or incidental skills cannot establish an automatic level. Advanced/expert job
depth is not established merely by a course project. Missing skills, depth gaps,
unresolved requirements and separate eligibility constraints are displayed with
job and syllabus excerpts. Semantically ambiguous prose stays **needs review**;
matching does not spend on a new model call per job/view.

Published profiles use this policy; existing manual tracks retain their alias
policy until replaced, visibly distinguished in the job evidence panel. Both
reuse the existing queue, filters, stable track IDs and human override/staleness
rules. Full profile topics are separate from the legacy 30-skill rule summary.
Public job/search data and student records are unchanged.

Migration `0230_curriculum_syllabuses.sql` must run before the new API. Admin
session-cookie access is checked on every operation and again around each model
step. Analysis start also requires the existing paid-AI entitlement and attributes
calls to the initiating user with `feature:curriculum-analysis`. No entitlement is
granted by this feature. Draft creation/review and publishing cached results make
no model call; they do not need paid entitlement. Model changes require a fresh
draft rather than mixing results from different models.

New private routes, under `/api/v1/team/curriculum`:

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/syllabuses` | Latest 100 drafts/versions and progress |
| POST | `/syllabuses` | Validate/persist or reuse a draft |
| GET | `/syllabuses/:id` | Progress, analysis; `?include_source=true` explicitly includes original source |
| POST | `/syllabuses/:id/analyze` | Paid admin starts/resumes background analysis; returns 202, or 200 when already ready |
| POST | `/syllabuses/:id/publish` | Publish reviewed analysis using `expected_version`; 409 preserves conflicting drafts |

Tests cover an anonymized 880-unit export structure without lost final modules, citation
hallucinations, depth validation, output bounds, 22 synthetic matching cases,
provider failure/retry, paid and admin gates, publication conflicts, projection,
human overrides, daily limits/cache reuse and frontend editing races. Before
rollout, review at least 20 real jobs and perform a configured-model/live worker
acceptance check. A PR or local tests do not establish deployed matching quality.
Rollback can retain all source/history tables while restoring the prior app;
disable the new authoring path and retain the last safe mapping revision.

The optional `CURRICULUM_MODEL` selects only the syllabus extraction model using
the existing gateway and credential configuration. Unset, it uses `LLM_MODEL`.
Changing models requires a new draft; existing completed results retain their
original provenance. Paid access and user attribution still apply.


## Calibrated syllabus coverage

Published syllabuses retain the conservative minimum: at least two distinct
covered technical skills, every mandatory technical group covered at practiced
or applied depth, no unresolved technical clause and no truncated description.
Repeated alternatives satisfied by the same technology do not inflate the minimum.

Known, complete soft-skill clauses are stored as `soft_skills` and displayed
separately. Language and portfolio eligibility is also retained separately. Mixed
clauses are split before classification; an unknown technology cannot disappear
because its clause also mentions communication, a degree or experience. Unknown
wording continues to require review. These labels never establish student
eligibility, English proficiency, experience or portfolio ownership.

Explicit OR lists and parenthesized groups retain the employer's grouping.
JavaScript/TypeScript is a recognized language alternative; arbitrary slash lists
such as HTML/CSS are not silently treated as OR. Ungrouped mixed AND/OR remains
unresolved. Source text, strongest mandatory depth, negation and missing-skill
evidence remain visible.

API operations are scoped: consuming/integrating and developing/designing APIs
require the corresponding named, source-backed taught capability. REST/RESTful
aliases additionally require literal REST evidence in that capability's cited
source/subtopics. API testing, browser storage APIs and framework familiarity do
not imply REST integration or API design. Missing citation coverage is a profile
review issue, never permission to invent teaching.

Matcher fingerprint `curriculum-v3` invalidates earlier projections when the
normal worker/detail refresh touches them. On deployment, restart the existing
bounded catalogue scan; keep human reviews and mark older evidence stale. This
calibration does not require a schema migration or per-job model calls.

## Public curriculum browsing

Curriculum browsing remains available at `/curriculum/<track-id>`, a server-rendered,
paginated list using the shared job rows. Switching curriculum resets pagination.
Labels follow the manager's existing mapping, including future enabled tracks.
The homepage curriculum section is currently removed at the product owner's request;
its loader no longer fetches curriculum counts.

Public reads are `GET /api/v1/curriculum/tracks` and
`GET /api/v1/curriculum/tracks/:track/jobs?limit=20&offset=0`. Both use the public
IP read budget. Disabled/unknown tracks return 404. The listing uses the standard
job list envelope and pagination window. There is no public syllabus, matching
evidence, reviewer identity or private notes endpoint.

Counts and lists share `curriculum_public_jobs`: only open, public, canonical
postings with the current mapping and matcher version, no pending input edits,
and no stale human override. A current human override takes precedence, including
an explicitly empty selection. Tracks can overlap; a course match does not prove
experience, language, location or other eligibility. Existing legacy tracks keep
their existing skill-overlap semantics.

Summary counts are cached for up to 60 seconds under mapping/matcher version keys.
On a cache miss, the count query first filters effective tracks against the
enabled public track IDs using the existing GIN index. Empty and disabled-only
projections cannot contribute to those counts and do not need job visibility
joins or label expansion. Enabled zero-count tracks still appear in configured
order. The same public projection enforces all visibility and version checks.
The result list rechecks public visibility on every request. A failed summary
shows unavailable, rather than invented zero counts. While the bounded catalogue
scan is incomplete, the results page explains that counts cover processed jobs so far.

Result pagination first materializes only eligible job IDs from that same public
projection, without an ordering or limit inside the eligibility scan. It counts
those IDs with a window before taking the requested page, then fetches only that
page's full job rows. This prevents a sparse track from selecting a backwards
primary-key walk through historical projections just to try to fill a page.
Nonempty pages carry their exact total from the same SQL statement/snapshot;
empty tracks and offsets beyond the end use the existing count query because
there is no window-count row to read. Ordering remains descending job ID.

Migration 0233 adds a concurrent partial index over public, open, canonical job
IDs. Counts can check that visibility with an index-only lookup instead of
fetching tens of thousands of full job heap rows. Apply it before the summary
release; normal PostgreSQL visibility rules still recheck recently changed pages.
It needs no search index rebuild, cache TTL change or timeout increase.
Published mapping/matcher checks, dirty-input exclusions, current
human overrides and public/open/canonical visibility remain in the shared view.
Deploy only the rebuilt backend; frontend and worker images remain compatible.

Deployment order: apply additive migrations 0231 and 0232 before releasing the
app and worker. The concurrent index migration runs outside a transaction.
Existing projections start with an empty matcher-version stamp and remain hidden
until the normal worker revalidates them. Each worker run prioritizes at most 100
recent unversioned current-mapping projections within its existing total budget,
then continues normal dirty-job processing and the bounded scan. There is no
catalogue-wide matching or data update inside the migration. A rollback can retain
these additive schema objects; older app versions will not publish their
unversioned writes through the new public endpoints.
