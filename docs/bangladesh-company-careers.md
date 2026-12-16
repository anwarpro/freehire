# Bangladesh company career collection

This feature collects company career pages through the existing ingestion,
identity/deduplication, closure and incremental search-indexing pipeline.
It includes a moderator source manager at `/moderation?tab=careers` and a curated
ten-company onboarding shortlist. **Seven collection methods are supported; three
entries have explicit manual fallbacks.** This is not a claim of ten automated
collectors, or of BDJobs/LinkedIn collection.

## Verified source shortlist

Checked against the companies' public career pages and their own application
feeds on 2026-11-05. Counts below describe the upstream verification snapshot,
not persisted/searchable job counts: catalogue policy and deduplication still apply.

| Company / official career page | Collection method | Verification snapshot / limitation |
| --- | --- | --- |
| [Vivasoft](https://vivasoftltd.com/career/) | Open Apply Now links → Novara public job API | 5 active postings; exact publication and application-deadline timestamps. Closed tiles are excluded |
| [Cefalo Bangladesh](https://career.cefalo.com/) | Cefalo public jobs API; HTML detail for active roles | 0 active, 3 explicitly expired postings. The landing page still advertises these under Current Openings; the API's expiry flag is authoritative |
| [Enosis Solutions](https://careers.enosisbd.com/) | Existing Pinpoint adapter, custom career hostname | Valid empty `data` array, 0 active postings; an empty structured feed is distinct from a failed request |
| [Dynamic Solution Innovators (DSi)](https://app.hrythmic.com/recruit/openings/company/dsinnovators/) | Configured server-rendered Hrythmic listing/detail | 1 active posting; original per-job link and full description verified |
| [Ollyo](https://ollyo.com/careers/roles/) | Configured server-rendered listing/detail | 3 active postings; original per-job links and full descriptions verified |
| [weDevs](https://wedevs.com/career/) | Career-page links → lounge.wedevs.com job descriptions | 3 active postings; additional detail host explicitly configured. Location stays unknown unless the source states it |
| [Brain Station 23](https://brainstation-23.easy.jobs/) | Easy.jobs public careers API | December 14: official site links this board and board links back. Eight open cards match eight API details; list paging/counts and every detail must succeed. Employment-type numeric codes are not guessed |
| [SELISE](https://selisegroup.com/about-us/#selise-career) | Manual fallback | Probe returned a challenge page rather than a vacancy list |
| [BJIT](https://bjitgroup.com/career) | Manual fallback | Initial HTML says no vacancies before JavaScript loads its API. A complete public feed has not been verified; that HTML is not accepted as an empty feed |
| [Mediusware](https://mediusware.com/career) | Manual fallback | URL-only discovery is not configured. December 14 verified custom HTML reads two roles with explicit deadline selectors |

The next source areas remain [BDJobs](https://jobs.bdjobs.com/) and
[LinkedIn Jobs](https://www.linkedin.com/jobs/), under their own major deliveries.
These URLs are research targets, not connected collectors.

## Add another company without a code change

1. Sign in as a moderator and open **Moderation → Company career pages**.
2. Enter the company name and public HTTPS career URL, or choose **Configure**
   on a supported shortlist entry.
3. Choose **Preview collection**. Recognized ATS pages reuse the existing adapter;
   custom pages may expose schema.org JobPosting data directly.
4. For custom HTML, expand **Configure custom HTML selectors**. Supply the job-link
   selector and the full-description selector; configure title, location, posted
   date and next-page selectors when needed. A deadline selector also requires a
   custom job-link and description selector: choose ISO, day/month/year, or day month-name/year
   and the source timezone (for example `Asia/Dhaka`). A date-only deadline includes
   the whole stated day; timestamps retain their published offset. The selector
   must match exactly one parseable date on every detail page, otherwise the
   board fails verification. For an employer that genuinely omits dates on some
   roles, explicitly allow missing deadlines; only a zero-match result becomes
   unknown. Multiple or malformed dates still fail, and unknown updates preserve
   an already-known deadline through the existing job upsert. Text may include `Deadline:` or `Application deadline:`. Cross-host detail links need an
   explicit hostname allowlist. Only use a fallback location the source confirms.
5. Inspect the active/expired counts and sample job titles. **Enable collection**
   verifies again and writes a pending board through `boardcatalog.Inserter`.
   A stale preview cannot enable an edited draft in the UI.
6. Check the collection status after the scheduled worker runs. **Pause collection**
   retires the board without deleting job records. To replace settings, pause first
   and configure the source again; stable job URL identities survive re-enabling.

Unsupported JavaScript-only sites need a verified adapter/feed. Supplying their
URL alone does not turn them into working collectors. Manual publishing remains
available while access is investigated. A formerly blocked shortlist URL can be
verified with a custom configuration once its public HTML becomes readable.

## Crawl safety and lifecycle

Custom HTML reads at most 20 listing pages and 200 jobs. Pagination loops, caps,
failed listing pages and unknown empty pages fail verification. A zero-job HTML
page succeeds only with its configured, source-verified empty-list notice; text
inside scripts/head/style is not an empty-list notice. Some sites do not publish
an observable empty notice yet: after their last vacancy disappears, collection
will require review rather than claiming a successful empty feed.

Per-posting unreadable markers use the normal pipeline's protection against
unproven closure; a crawl that reads none of its listed jobs fails. Complete
listing walks participate in the existing board-scoped 48-hour unseen close.
Explicit removals/expiry flags close retained postings through the same pipeline.
Vivasoft's exact deadlines are persisted and use the existing two-minute expiry
worker and application guards. Unknown source deadlines preserve a previously
known deadline; a moderator can clear/correct one through the job editor.

Custom job identity hashes the canonical original detail URL and is namespaced by
its career board. Title/description changes update the existing job. URL changes
are new source identities and the old posting ages out normally. Original links
remain on the shared job/detail views. No static job fixtures are imported into
production.

Outbound requests use the existing DNS/redirect-aware SSRF guard and body caps.
Only public HTTPS URLs without credentials or nonstandard ports are accepted by
the setup flow. Selectors are parsed CSS; no JavaScript executes. Preview/enable
are moderator-gated and use the authenticated outbound-fetch budget with a
30-second deadline. Raw upstream errors are not returned by the moderator API.

## Scheduling and failure visibility

The existing five-minute `refresh-jobs.sh` rotation shares slots between due managed
company boards and the existing provider rotation. When both lanes have work, at
most two consecutive slots select company boards, then one selects a general
provider. Each lane keeps oldest-attempt ordering; Facebook remains in the enabled
provider lane. The streak persists across cron processes under the collection
lock. If one lane is empty, the other uses the available slot. This bounds
starvation when the number of managed companies exceeds hourly slot capacity.
Actual freshness grows with board count and collection duration; the one-hour
company interval is a minimum, not a guaranteed refresh frequency. A managed source is attempted at most once per hour. The existing
collection lock prevents parallel collectors. Attempts are stamped even if a
worker fails early, so a broken source cannot monopolize every run. Worker
cooldown/quiet backoff may delay an actual HTTP fetch.

`next-collection.py` returns provider/board/region as data, never shell code.
Scoped runs pass the existing `--board`/`--region` arguments to ingest. Company
sources do not require edits to `enabled-providers.txt`. The general source
rotation remains governed by that policy file.

The moderator view shows pending/healthy/failed/paused, last attempt, last success,
consecutive failures, saved count and cooldown. Raw errors stay in operator logs.
`logs/collector-results.log` identifies each run's exit code and log path. Scoped
runs retain separate `logs/collect-<provider>-<board-hash>.log` files, so one
company does not overwrite another's failure details. Retired board rows stay in
the manager; retirement uses the existing catalogue behavior for health cleanup.

## Deploy and initialize

Use the [full deployment procedure](../ops/hero-jobs/README.md). Apply migrations
0212–0214 **before** the new app/tools: nullable board configuration and the
expanded, separately validated source-management surface constraint. Rebuild
app, web and tools. No search reindex or existing-board backfill is required.

The deployment installs the selector script alongside `refresh-jobs.sh` and
attempts initial shortlist verification/enabling once. Successful completion sets
`state/career-shortlist-initialized`. Remote failures leave that flag unset and
are logged in `logs/career-shortlist-bootstrap.log`; they do not fail healthy
application deployment. Enabled sources still appear in the source manager.

To inspect/retry explicitly from `/opt/hero-jobs`:

```sh
# Public-source verification, no catalogue writes.
docker compose run --rm -T --no-deps --entrypoint /app/company-careers tools
# Reverify and enable supported entries; existing live boards are not duplicated.
docker compose run --rm -T --no-deps --entrypoint /app/company-careers tools --apply
```

The three fallbacks are recorded as fallbacks and are never enabled by this command.
Live deployment and a signed-in moderator check remain separate from local
implementation/PR completion. Keep the expansive schema on application rollback.


## Easy.jobs source contract

`easyjobs` boards are tenant labels (for example `brainstation-23`), recognized from
`https://<tenant>.easy.jobs/` and its individual job/application links. Vendor
application, asset and analytics hosts are not tenants. The adapter uses the same
keyless `/api/career/home` and `/api/career/job/<slug>` endpoints as the public UI.
Home can contain an entire array or a paginator; paginator pages must retain the
same company/total/last page and reach the distinct advertised total. Caps (100
pages / 2,000 postings), duplicate identities, unknown response/state, changed
expiry format or any unreadable detail fail the board; failed crawls cannot
prove unseen closure. Each detail must match the listed id/slug and tenant company.

Native ids remain stable when slugs change. Requirements, responsibilities (the
API's `responsibilies` field) and benefits are sanitized; address country and work
mode remain structured source facts. Unpublished numeric employment/salary enums
are not inferred. Date-only expiry includes the whole employer calendar day: a structured
Bangladesh employer address selects Asia/Dhaka, otherwise the existing UTC-day
convention remains. Explicit timestamp offsets are retained; an explicit closed
or expired detail state also closes a posting. One shared request/second budget
is a conservative initial pace, not a measured vendor limit. No candidate login,
application, assessment or authenticated API is used.

Supporting an adapter does not activate a board. Moderator Preview/Enable,
scheduled collection, persisted deadlines and public search visibility must still
be verified on the deployment host before marking this source shipped.

## Employer category labels

Custom HTML configurations can select `category` from each detail page and map
source-authored labels through `category_map`, for example `{"SQA":"qa"}`.
The selector requires custom `links` and `body` selectors and exactly one nonempty
label per posting. At most 30 labels may map to existing canonical categories;
keys match without case or whitespace differences. Unmapped labels use the normal
title classifier. This is a source-specific interpretation of verified employer
metadata, not a global expansion of ambiguous title abbreviations.

In the moderator source form, configure the employer category selector and JSON
label mappings, preview, then enable. Existing settings round-trip through the
form; malformed JSON disables preview and enable. A source markup change that
removes or duplicates the selected label fails collection instead of guessing.

## Named English deadlines

Choose `deadline_format: "english_date"` for employer dates such as `31 Dec 2026`,
`31 December, 2026`, `December 31, 2026`, or `30th June 2026`. English month names
make the order explicit. Numeric dates, date ranges, invalid calendar days and
extra time/timezone text fail verification. Date-only deadlines still include
the full advertised day in `deadline_timezone`; existing formats are unchanged.

## Explicit application state

Some employers keep expired cards in their career listing and close applications
without publishing a deadline. Configure `status` to select one authoritative
application region and `status_map` to interpret its exact published notices, for
example `{"Apply for this position":"open","Applications are currently closed for this role.":"closed"}`.
Notice matching folds case/whitespace within that region and ignores script/style
text. Unrecognized or conflicting states, or a missing/ambiguous region, fail the
board. A closed state uses the existing removal pipeline without fabricating a
date; an open state cannot override an expired deadline. Configuration is optional
and existing collectors retain their behavior.

## Structured detail location fallback

A configured `location` selector also supplies a fallback on a detail parsed from
JobPosting data. Use it when the publisher omits a usable structured address, such
as a text-only postal address unsupported by the shared schema reader. A usable
structured location keeps precedence, then the detail selector, then an explicitly
verified default location. Structured descriptions and publication timestamps stay
intact; this does not replace an old posting date with the crawl date.

## Structured roles on one page

When complete JobPosting records identify roles with URL anchors, the collector
keeps each anchor in the posting URL and stable identity. Tracking parameters are
still removed, duplicate copies of the same role are collapsed, and other hosts
remain rejected. Board/crawl identities remain anchor-free. A title or description
edit does not change the posting identity.

## Full HTML descriptions with structured metadata

Set `structured_metadata: true` with custom links/body selectors when JobPosting
contains only a short summary. The full selected HTML description is combined with
the matching structured employer, publication date, expiry, location and employment
type. Exactly one JobPosting and an equal title (case, whitespace and HTML entities
normalized) are required; missing, ambiguous or unrelated metadata fails verification.
Leave the posted selector blank. The earliest published structured/HTML deadline
wins, including when the HTML deadline is optional. Existing configurations retain
their behavior unless this option is enabled.

## Reviewed company labels for brand collisions

An official domain can distinguish unrelated employers that share a normalized
brand. Set `reviewed_company: true` to use the reviewed input company label, such
as `Doodle Inc. (thedoodleinc.com)`, instead of an unqualified structured name.
Verify the official domain and employer before opting in. This is source-scoped,
not a global name alias; it does not modify job identity, dates or geography.
Existing records are updated through the normal board-scoped ingestion path.

## Bulk discovery and automatic onboarding

Company lists now expose **Bulk career discovery**. `POST
/api/v1/moderation/company-candidates/discovery` queues up to5,000 unlinked,
non-ignored candidates (`candidate_ids` optionally narrows the selection).
`automatic: true` authorizes enabling verified sources; false discovers only.
Duplicate requests preserve the existing task's policy and progress. Existing
board/social references and all ordinary import/review behavior are unchanged.

The durable PostgreSQL queue survives restart. The existing `company-careers`
worker supports `-discover -limit=50 -workers=2`; production drains requested tasks
once every15 minutes under its own lock, with a10-minute run budget and90 seconds
per candidate. The discovery walk follows at most8 observed public pages; existing Preview may
fetch linked role details within the same90-second candidate budget. It reuses the
SSRF-guarded client and existing ATS recognizer/Preview, and never guesses a tenant
or generates custom selectors. Concurrency is bounded separately from ingestion.
Unreachable sites/timeouts retry at30/60 minutes, up to3 attempts; expired crash
leases are reclaimed and exhausted leases become failed, never permanently running.

Automatic approval requires one unshared website domain, matching employer brand
in page titles/headings, an observed hiring link, a complete nonempty supported
feed, matching role employers, readable descriptions, classified active roles and
valid source dates. Native boards also require their own matching brand. Generic
feeds with unaccounted hiring links need review. Existing public company slugs,
registered company groups, source duplicates, redirects to another domain,
unclassified roles, unsupported HTML and unproven empty pages do not auto-enable.
These deterministic checks are conservative evidence, not proof against a forged
website; supplied domains and provisional name groups still require review when
ambiguous. No paid AI, search vendor, social expansion or access bypass is used.

Board insertion, version-checked candidate linking and an explicitly automatic
review event commit together. Human edits fence an in-flight task into stale;
attempt fencing rolls back an expired worker's writes. Original notes and source
publication dates/countries remain unchanged. New sources use ordinary ingestion
and indexing; an enabled board or Preview count is not a searchable-job receipt.

`GET .../discovery?state=needs_review&after=0` exposes paginated evidence/reasons and
state counts. The moderator can open the existing company review, inspect hiring
links and retry unresolved candidates with `POST .../discovery/:id/retry`.
Ignored/linked/enabled candidates cannot be retried. Failed source collection is
reported through existing career-source health; fixes and new adapters retain
separate PRs, while supported company registrations are database data.

Apply migration0227 before deploying the API/worker and install
`ops/hero-jobs/discover-company-careers.sh` with the updated cron. Pause discovery
reversibly by removing its cron entry or using the deployment flag; do not delete
queue rows or reset task attempts to hide failures.


## Adaptive24/48/72-hour collection

The later adaptive scheduler supersedes the original minimum-one-hour company
rotation described above. Current policy, independent general/company locks,
bounded batches, provider-wide exclusion and read-only due/lag status are in the
[operator guide](../ops/hero-jobs/README.md#adaptive-managed-company-scheduling).
An enabled source is immediately eligible for its first collection; thereafter
existing complete-listing fingerprints and quiet streaks choose24/48/72 hours.
Failure cooldowns and upstream latency can delay an actual fetch. No jobs are
re-dated, reclassified or closed merely because a scheduled run skips a source.


Automatic onboarding additionally requires unique, nonempty source posting IDs
and valid HTTPS posting URLs. Native board redirects and the verified collector
entry must retain the same provider, tenant and region. Unsupported regional
resolution remains a review exception; it never silently uses a default region.
These checks do not modify manually reviewed configurations or existing job IDs.

A generic single-posting detail is never auto-enabled as a company feed merely
because it contains a complete JobPosting record. Automatic generic entries must
identify a recognized hiring-list section without an unreviewed query filter.

The legacy career-source manager remains bounded at5,000 managed rows, enough for
the current3,435 provisional groups; bulk discovery results use51-row cursor
pages. A successful bulk activation must not break the older manager at201 rows.
The source registry bound is separate from the public job catalogue.

Generic auto-onboarding also checks visible role cards and application/closed
controls, including cards with no detail links. More role controls than structured
records, unaccounted role titles, or schema-only data without visible role proof
requires review. A real Octarnal canary exposed three closed cards versus one
structured record; its new source was paused and its candidate reference retained
before full-list activation. Paused sources show paused collection state and remain
in review; linked/paused sources cannot be retried as new registrations.

### weDevs public recruitment feed

The current career page populates `[data-openings]` with the public WP ERP jobs
endpoint on `lounge.wedevs.com`. The existing weDevs careerpage profile now reads
that observed feed and validates every visible posting's ERP detail page. Its board,
provider and URL-derived posting identities remain unchanged; stored profiles do
not require replacement or a health reset.

The employer's own frontend omits test/dummy titles, elapsed expiry days, and jobs
without an expiry whose publication day is at least90 days old. The collector
mirrors these explicit visibility rules, including the site's UTC date-only day
boundaries. It does not invent an application deadline for the90-day rule or a
publication timezone for unqualified local timestamps. A complete feed with no
visible jobs is a successful empty monitor. Missing/malformed feeds,100-row
saturation, changed page contracts, duplicate identities or unreadable/mismatched
details fail the board. Live verification found five API records, all test/old
entries hidden by the employer's current rules; they are not new vacancies.

### Shared structured career templates

Career selectors now compile as CSS selector groups. Previously the default
comma-separated `/job/` and `/jobs/` selector was passed to the single-selector
parser and silently found no links. The shared reader also follows observed
`/career/`, `/careers/`, vacancy, position, role and opening detail URL families,
using the existing JobPosting decoder for employer, full description, dates and
geography. It follows explicit next-page links and fails on missing pages, loops,
JavaScript load-more controls or the existing page/job caps.

WordPress Job Openings list/grid cards use their published template selectors.
Their `data-listings` page-size bound must be readable and unsaturated; every card
must name a posting. Explicit expired cards remain removed entries, with no invented
deadline or new open advertisement. Plugin assets alone do not prove an empty feed.
Other unknown/partial templates retain review status.

Discovery deduplicates only actually observed same-company redirects, preserving
one canonical listing instead of treating `/career` and `/career/` as two boards.
Posting-detail paths remain ineligible as whole-company sources. A detail skip no
longer overwrites an earlier listing failure. Employer identity, readable complete
inventories, category, duplicate-company and version/lease fences remain required
before automatic activation. Coverage observations are not verified-source counts.

A stated structured deadline must be parseable before a role can be approved.
Besides ISO dates/timestamps, numeric day-month-year and month-day-year are accepted
only when they identify a single calendar date (for example16-12-2026). Ambiguous
01-02-2026 or malformed values fail verification rather than silently becoming
unknown expiry. Date-only values retain the existing inclusive-day UTC convention;
ambiguous publication dates remain unknown and are not assigned a guessed timezone.
