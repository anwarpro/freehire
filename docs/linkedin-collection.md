# LinkedIn job collection

Native LinkedIn job collection searches worldwide by default. Bangladesh is an optional
location filter, not an eligibility requirement. Public job descriptions flow
through existing normalization, search, source health and team assignment tools.
No LinkedIn account, cookies, paid service or Python worker is required for native
job listings. Admin-managed company/group post intake is described below.

## Search scope and configuration

The `linkedin` boardless source is registered by `hero-bootstrap` and included in
the enabled-provider rotation. Each run searches software engineer, frontend
developer, backend developer, Python, data analyst and machine learning. It reads
two pages per term, deduplicates by native posting ID and fetches current details.
Requests are paced at one every two seconds. This is bounded discovery, not the
complete LinkedIn catalog.

Optional runtime variables pass through the tools service's existing `.env` file:

| Variable | Default | Accepted values |
| --- | --- | --- |
| `LINKEDIN_LOCATION` | `Worldwide` | Search hint up to 200 bytes; e.g. `Bangladesh` or `London` |
| `LINKEDIN_KEYWORDS` | Six terms above | JSON array of 1–12 nonempty terms, each up to 200 bytes |
| `LINKEDIN_MAX_PAGES` | `2` | Integer 1–5 per term |

The combined budget is at most 30 listing pages and 300 distinct jobs per run.
Invalid configuration fails before requests. A posting's actual location is
preserved; a search hint does not prove eligibility or remote availability.
Changes to runtime configuration apply to the next tools container. For example,
set `LINKEDIN_LOCATION=Worldwide`, `LINKEDIN_KEYWORDS=["python developer"]` and
`LINKEDIN_MAX_PAGES=1` for a narrower search.

Use `refresh-jobs.sh` for scheduled collection: it holds the shared collection
lock. The provider joins the existing five-minute rotation, not a separate
five-minute full-catalog crawl.

## Identity, edits and closure

Postings retain `source=linkedin`, their native ID and canonical
`https://www.linkedin.com/jobs/view/ID/` URL. Titles, companies, descriptions,
locations and employment types come from current details. Listing publication
dates are retained when available; relative prose is not turned into invented
exact timestamps. Descriptions use the shared sanitizer.

Single-link intake recognizes numeric and title-bearing URLs, including country
subdomains and tracking parameters. It shares the collector's identity: importing
a link and later discovering that posting updates one row. Existing assignment
and follow-up tools work on those stored jobs.

Discovered details are re-read on subsequent runs. Edits use the existing refresh
and search-outbox pipeline. Disappearing from search never closes a posting:
LinkedIn opts out of absence-based sweeps. Only a direct detail 404/410 or the posting's
own “No longer accepting applications” marker closes it. A later readable active
detail can reopen it.

`check-linkedin.sh` runs every six hours, sharing the collection lock. It checks a
shuffled sample of up to 100 open postings unseen for 48 hours, at two-second
intervals. The existing liveness mechanism requires two explicit expired verdicts
before closure. It stops on the first uncertain response. This is bounded stale-job
verification, not guaranteed full coverage per run; it does not refresh old
content outside discovery.

## Failures and operations

Guest endpoints can change or become unavailable. Search failures, malformed cards
and entirely empty discovery fail visibly. Detail refusals (403/429/999), or three
consecutive unreadable details, stop the run. Other unreadable details never
replace stored content or become closure evidence. Login walls, redirects and
footer text are not expiration signals.

Inspect collection logs and existing public `/status` source health for attempts,
errors and last success. Probe outcomes appear in `logs/linkedin-liveness.log`.
Failed runs preserve existing jobs. If public access stops working, pause the
source in the enabled-provider policy and use the moderator manual form with the
original posting URL. Link intake shares the same guest access and can also fail.

## Access alternatives checked on 2026-11-06

- The native Go adapter uses anonymous LinkedIn guest search and detail endpoints.
  Both answered from development and the production host. A complete six-term,
  two-page Bangladesh probe returned 87 readable active postings and three
  unreadable details. This was a probe, not production ingestion. Worldwide
  defaults and non-Bangladesh locations are covered in adapter tests. A subsequent
  live worldwide probe through the Go adapter returned 10 readable postings from
  Singapore, Finland, South Korea and the US, including Apple, AWS, Wolt, Grab and
  JPMorganChase. No production job records were written by these probes.
- [JobSpy](https://github.com/speedyapply/JobSpy) is an MIT-licensed Python
  alternative. An isolated `python-jobspy==1.3.0` test with worldwide search and
  `fetch_description=True` returned five postings with descriptions across Finland,
  Singapore, South Korea and the US. It would add a Python runtime and dependency
  lifecycle; it is not part of this project's production image.
- [Apify's Bebity scraper](https://apify.com/bebity/linkedin-jobs-scraper) offers
  managed public-job collection and structured output. Its advertised starting
  price at review was $1 per 1,000 results; selected options may cost more. It
  needs an account/token and usage budget. This native-job actor was researched,
  not integrated; the company/group post actors described below are implemented.
  The [dataset API](https://docs.apify.com/api/v2/actor-run-sync-get-dataset-items-post)
  could support a future adapter if managed collection is chosen.
- LinkedIn's [Job Posting API](https://learn.microsoft.com/en-us/linkedin/talent/job-postings/api/overview)
  is a partner publishing integration, not a general public job-search API.

The native adapter reuses existing Go HTTP clients and ingestion lifecycle. None
of these approaches promises complete worldwide coverage or permanent guest
access. No LinkedIn credentials or paid scraping runs were used.

## Validation

Synthetic adapter tests cover worldwide defaults, optional configuration, both
observed card layouts, pagination/deduplication, canonical links, sanitation and
failure/closure distinctions. Database tests cover link-first then crawl identity,
edits, failure preservation, explicit closure/reopening and search-outbox updates.
Liveness tests distinguish active details, explicit removal, redirects and access
walls. Deployment and production collection remain separate verification steps.

## Admin company and group sources

Team admins can open **Team workspace → LinkedIn sources**, add an HTTPS company
page, company posts page, or group URL, and pause or re-enable it. URLs are
canonicalized so company root/posts links and tracking variants cannot create
separate sources. Reviewers and ordinary accounts cannot read or change this
configuration. Migration `0220` seeds Talent Mesh Tech, NextIntern Bangladesh and
group 40257012; apply it before rolling out the server and tools image.

### Apify collection

Company and group feeds default to Apify. Native LinkedIn job search/detail
collection remains on the existing guest adapter. The default actors are
[automatic/linkedin-company-posts-scraper](https://apify.com/automatic/linkedin-company-posts-scraper)
and [steadyfetch/linkedin-group-posts-scraper](https://apify.com/steadyfetch/linkedin-group-posts-scraper).
These are separate actor contracts for company posts and public groups. Company
posts URLs are mapped to company root URLs for the company actor. Group post
permalinks retain their native `groupPost` identity.

Configure the following in `/opt/hero-jobs/.env` (mode 600), used by both server
and tools through the deployment's existing `env_file`. Keep credentials out of
Git and chat; refresh the app/tools containers after changing their environment.
The admin page reports configuration presence and limits without returning tokens.

| Variable | Default | Meaning |
| --- | --- | --- |
| `APIFY_TOKEN` | Required for Apify | API token with actor run/read/abort, dataset read, and company OUTPUT read access; the group actor also needs its documented account-memory store permissions |
| `LINKEDIN_FEED_PROVIDER` | `apify` | `apify` or the optional `direct` public HTML adapter |
| `LINKEDIN_APIFY_MAX_POSTS` | `20` | 1–20 posts per source attempt |
| `LINKEDIN_APIFY_MAX_CHARGE_USD` | `0.10` | Actor charge cap per source run, 0.01–1.00 USD |
| `LINKEDIN_FEED_INTERVAL_HOURS` | `6` | Minimum 6–168 hours between source attempts |

The existing `ingest linkedin` schedule attempts due enabled feeds after native
job discovery. A database claim reserves an attempt before the paid request and
rechecks enabled state and interval atomically: overlapping workers and worker
crashes cannot immediately start another paid attempt. An interrupted claim says
`collection_pending`; its next eligible attempt is after the interval. Source
cards distinguish that state from completed failures.

Apify starts are not retried automatically. Runs receive a 60-second remote
execution timeout, 256 MiB memory and an explicit `maxTotalChargeUsd`; polling is
locally bounded and cancellation attempts to abort a known unfinished run.
Each source has a 180-second collection/extraction deadline (90 for direct HTML).
Repeated company retrievals can still be billed even when our job cache deduplicates
results. With the defaults and three enabled sources, scheduled actor caps sum to
at most $0.30 per cycle and four cycles per day; other Apify account/API charges
and explicitly invoked probes are separate. No plan purchase is automated.

A successful actor run must also return valid source-attributed records. Samples,
wrong-company/group results, unsafe post URLs, private groups, failed runs,
malformed output and budget/access error rows fail visibly. An explicitly
attributed `no_data`/date-window/repeat status may return zero posts. Image-only
posts need manual intake; there is no OCR. Group runs request `includeSeen` so
provider-side history cannot suppress a retry after local extraction fails.

Posts reuse the existing vacancy extractor (`LLM_BASE_URL`, `LLM_API_KEY`,
`LLM_MODEL`); missing extraction setup prevents a paid run. Cached results include
non-vacancies. Changed text or a changed exact timestamp is extracted again.
Only supplied non-estimated publication timestamps are retained. Jobs use
`source=linkedin` with canonical original activity/UGC post links and stable
post/title/employer identities. Existing ingest normalization, deduplication and
search outbox writes apply. A title/employer correction can create a new identity;
review the previous posting manually. Missing posts never prove closure.
Post-derived jobs require manual closure and are excluded from guest job-detail
liveness checks. Pausing retains already collected jobs and prevents subsequent claims; an in-flight
run may finish.

### Test the supplied URLs before enabling production collection

The tools image includes a bounded probe (no LLM and no database writes):

```sh
docker compose run --rm -T --entrypoint /app/linkedin-feed-probe tools \
  https://www.linkedin.com/company/talent-mesh-tech/ \
  https://www.linkedin.com/company/nextintern-bangladesh/posts/ \
  https://www.linkedin.com/groups/40257012/
```

From the source checkout, `go run ./cmd/linkedin-feed-probe <URLs...>` uses the
same client. It accepts at most three distinct sources and at most three posts
each, with the configured per-run charge cap. Its JSON contains real returned
posts or explicit errors, never the token. A zero exit status alone does not mean
there were vacancies: inspect actual text, source URLs, dates and counts.

### Live access verified on 2026-12-01

With the configured deployment token, the bounded Apify pilot returned three real
posts each from Talent Mesh Tech, NextIntern Bangladesh and group 40257012: nine
posts total, with original permalinks and publication timestamps. NextIntern
included an IDLC internship announcement; the group included NeuraTech's Network
& System Administrator vacancy and a junior Laravel/React developer vacancy.
Talent Mesh's sample included link-only posts; retrieving a post does not itself
establish that enough vacancy text exists to create a job.

The first company runs exposed a root-URL requirement, and the first group run
exposed `delivered`/`input_note` statuses and native `groupPost` permalinks. Those
observed contracts are now covered by tests. The corrected live pilot succeeded
for all three sources; it did not insert jobs, deploy code, or verify complete
history, images, future availability or the quality of every extracted vacancy.

Direct HTTP still returned 999 for company posts pages and a sign-in page for the
group. Apify therefore establishes an alternate retrieval method for these
sources. Private group membership is not supplied. Image-only and link-only
vacancies can require manual intake; there is no OCR or automatic following of
article links. Returned article/application links are preserved in extraction text.
Production merge/deployment and end-to-end scheduled acceptance remain separate.
