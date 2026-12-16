# Internal jobs deployment

This directory owns the deployment for `jobs.programming-hero.org` on DigitalOcean.
The source checkout is `/opt/freehire`; runtime configuration, `.env`, backups,
logs, and collection cursors are kept separately in `/opt/hero-jobs`.

## Deploy a fork revision

```sh
cd /opt/freehire
git fetch origin
git switch codex/internal-deployment
git pull --ff-only origin codex/internal-deployment
sudo sh ops/hero-jobs/deploy.sh
```

The deploy command builds the application and worker tools from this checkout,
backs up PostgreSQL, applies pending migrations, refreshes the running services,
and checks HTTPS health. Database and search data live in named Docker volumes.
It preserves runtime credentials and source registrations on redeployment.
Never use `docker compose down -v`: it removes persistent data volumes.

Disk maintenance runs daily at 21:10 UTC. It shares the deployment lock, keeps
all container-referenced images and at least two rollback images per application
service, and only removes other `hero-jobs-{app,web,tools}:before-*` images older
than fourteen days. It prunes unused build cache older than seven days toward an
8 GB cache target. It never prunes volumes, backups, current `:local` images, or
images carrying unrelated tags. Shared image sizes are not additive with cache.
Preview with `python3 /opt/hero-jobs/disk-maintenance.py`; use `--apply` to clean.
The log reports free disk space and exits nonzero below 15% free; inspect this
before a deployment. This is retention and a local warning, not an external alert.

The initial schema dump clears its PostgreSQL session search path. If deploying
against a completely empty database, the first migration run can stop after
migration 0005. Re-running the migration command starts a fresh session and
resumes remaining migrations; do not baseline or skip unapplied files.

## Add a company using an existing adapter

Register a verified board with its provider, board identifier, and employer name:

```sh
sudo /opt/hero-jobs/add-source.sh greenhouse YOUR_BOARD_ID 'Your company'
```

Board identifiers come from the company's career URL or the provider's public
API. They are not arbitrary search URLs. The upstream `add-board` command checks
configuration but does not prove a board returns jobs; use `harvest-boards` to
probe a candidate list against its source before adding it.

`greenhouse-seeds.json` is a small initial candidate list, not an assertion that
all entries are live. Probe it and persist only boards that validate:

```sh
cd /opt/hero-jobs
docker compose run --rm -T --no-deps \
  -v /opt/hero-jobs/greenhouse-seeds.json:/seeds.json:ro \
  --entrypoint /app/harvest-boards tools \
  --apply -workers 2 -pace 1 greenhouse /seeds.json
```

Boards are stored in PostgreSQL. The source catalog is independent of the Git
repository, and remains in place when application code is updated.

## Bulk import for a larger catalog

Prepare a JSON array of board IDs or objects such as
`[{"board":"company-slug","company":"Company name"}]`, then run:

```sh
sudo /opt/hero-jobs/import-sources.sh greenhouse /path/to/your-seeds.json
```

The importer validates up to 50 candidates per batch and saves each completed
batch. This avoids losing an entire large discovery run when it hits a time
limit. Existing live catalog entries are skipped on repeat imports. Keep
large inventories and harvested data outside Git; commit integration code
and small curated source configurations.

For an ATS company inventory CSV with `name,slug,url` columns, the upstream
`seed-from-inventory` worker converts its career URLs into seed JSON without
writing to the database. Validate those generated seeds with the importer
before collection. No complete hosted Freehire catalog is bundled with the code.

The scheduled `expand-tech-catalog.sh` reuses Freehire's existing public
tech-inventory discovery, treating those URLs only as candidates. It validates
each board against its own ATS before registration. Logs distinguish candidate
counts from verified boards and collected postings. The generated inventory
stays on the server under `state/tech-seeds`, outside Git.

## Add an entirely new platform

Implement a source adapter under `internal/ingest/sources`, register it in
`sources.All`, and follow that package's instructions and tests. Commit the
integration to this fork and redeploy. A new adapter still needs its catalog
entries and any required API credentials. Indeed is not made available merely by registering its name. The [BDJobs collector](../../docs/bdjobs-collection.md)
reads the public IT/Telecommunication category through the site’s own search and
detail API; bootstrap registers it and the enabled-provider policy schedules it.
The [LinkedIn collector](../../docs/linkedin-collection.md) reads public guest
search and details worldwide, with optional location/keyword configuration and
bounded discovery. Bootstrap registers it and the same provider rotation runs it.

## Collector coverage and schedules

`hero-bootstrap` produces `source-inventory.json`, recording every compiled
adapter, whether it requires board IDs, and whether credentials are configured.
It also registers the available boardless sources through the upstream catalog
writer. Repeated initialization does not duplicate live entries.

- Collection: every five minutes, one provider per run, oldest attempt first.
- Application-deadline closure and incremental search indexing: every two minutes.
- [Curriculum matching](../../docs/curriculum-matching.md): every two minutes, up
  to 2,000 jobs / 75 seconds, with its own lock and resumable catalogue scan.
- [Profile job alerts](../../docs/hero-daily-job-alerts.md): every five minutes,
  at minutes 1, 6, 11, and so on. Delivery stays disabled until explicitly enabled
  after email setup; the existing worker honors each user's daily time and timezone.
- Supported board discovery: every two hours, one provider per run.
- Statistics/company index: every six hours.
- LinkedIn stale-job verification: every six hours at minute 47 UTC, up to 100
  postings per run, using the collection lock.
- Tech-company catalog expansion: daily at 22:45 UTC (04:45 Bangladesh).
- Database backup: daily at 20:15 UTC (02:15 the following day in Bangladesh).

Collection is sequential and memory-limited for the current 4 GB server.
`enabled-providers.txt` selects the tech-focused collection rotation. It keeps all
compiled adapters available while prioritizing worldwide tech listings. Add a
provider name there and redeploy to include its registered boards. The initial
target is 50,000–100,000 searchable listings; that target is not a claim that the
catalog has already reached it.

Being compiled, registered, or scheduled does not mean an upstream site is
reachable or that collection has succeeded. Check `logs/collector-results.log`,
`logs/collect-<provider>.log`, and `logs/discovery-<provider>.log`.

Some automatic discovery providers enumerate thousands of candidates and may
exceed the 30-minute budget before their validated boards are persisted. For
large catalogs, use bounded, verified seed batches rather than repeating the
same oversized discovery run. Start by adding the employers relevant to your
team; scale memory and collection capacity based on measured load.

## Measure the tech-job target

The database can include non-technical roles advertised by tech companies.
Measure the 50,000–100,000 target with the technical facet, rather than the
unfiltered catalog count:

```sh
curl 'https://jobs.programming-hero.org/api/v1/jobs/search?is_tech=tech&limit=1'
```

The response's `meta.total` is the matching searchable count. The facet value
is `tech`, not the boolean `true`; unknown classifications are excluded.

## Secrets, backups, and optional features

Real credentials belong only in `/opt/hero-jobs/.env`, mode 600. Never commit
that file, database backups, scraped data, logs, or SSH keys. Only the HTTPS
proxy publishes container ports; the database, Redis, backend, and Meilisearch
remain private to the Docker network.

Backups are local PostgreSQL archives retained for seven days. Configure
an off-server backup destination for recovery from loss of the Droplet.
CV uploads require persistent S3-compatible storage. LLM features, OAuth,
mail, and credentialed collectors require their respective credentials.
Website access protection remains deferred at the owner's request.

For Google sign-in, follow the [PH Jobs setup and verification guide](../../docs/hero-google-login.md).
The existing login provider needs its client credentials configured; no location
collection or additional profile workflow is part of this setup.

## Preserve integrations when updating upstream

Keep `origin` pointing to your fork and `upstream` pointing to `strelov1/freehire`.
Fetch upstream, merge its changes into your deployment branch, resolve conflicts,
run the required checks, push to your fork, and redeploy. Do not reset the fork's
branch to upstream: that would discard your integration commits.

## Bangladesh company career pages

See the [collection workflow and verified shortlist](../../docs/bangladesh-company-careers.md).
Moderators can preview, enable and pause company career URLs from
`/moderation?tab=careers`, including custom HTML configuration. Six supported
methods and four explicit fallbacks are tracked separately. Managed company
boards receive bounded priority in the existing five-minute collection rotation;
raw failures retain per-board logs. The full deployment verifies/enables the
supported shortlist and records initialization separately from service health.

## Facebook group sources

Admins add or pause public groups in **Team workspace → Facebook groups**.
The existing provider rotation picks up `facebook`; each group has its own
six-hour minimum interval and bounded Apify charge. Apply migration 0221 before
installing the new selector. See [Facebook collection](../../docs/facebook-collection.md)
for environment settings, coverage limits and release checks.

### Adaptive managed-company scheduling

Managed company sources use existing board-health signals:24 hours for active or
unknown inventory,48 after at least two unchanged listing observations,72 for a
proven empty listing fingerprint. A zero changed-row count does not prove empty
inventory. New sources are immediately eligible. Failures retry after a one-hour
minimum; existing failure cooldown and quiet-until pauses remain authoritative.
A changed listing resets the quiet streak and returns to the daily tier.

`refresh-jobs.sh` invokes `refresh-collections.py`. One general lane owns
`state/collect.lock`; one company lane owns `state/company-collect.lock`. Their
locks are independent, so a20-minute general run cannot starve companies. At most
one ingest worker per lane runs across cron invocations. Each company pass starts
at most8 due sources, stops starting work after4 minutes, and bounds an individual
company crawl to180 seconds including a30-second sweep reserve. It does not stamp
sources that were never started. Existing attempts/cooldowns survive redeployment.
The general lane retains its1200/120-second budget and enabled-provider policy.
Existing Facebook/LinkedIn sources participate without any social expansion.

General workers pass `--exclude-company-careers`, preventing provider-wide sweeps
from bypassing managed cadence. Catalogue provenance is preserved into ingestion;
excluded sources force board-only lifecycle sweeping. Cross-region ambiguity is
computed before exclusion, so unscheduled company postings cannot be closed as
unseen. Scoped company runs keep the normal pipeline, dedup and incremental index.

Read actual eligibility, tier, next due time, blocking reason and overdue seconds:

```sh
cd /opt/hero-jobs
python3 next-collection.py --status
```

This status command never advances the rotation or writes attempt stamps. Due
means eligible, not a guaranteed start time: upstream runtime, backoff and finite
worker capacity still apply. Search expiry remains handled by the normal index
worker independently of crawl intervals. The legacy three-line selector remains
available; production uses the independent lanes, replacing its former2:1 slots.

Deploy `refresh-jobs.sh`, `refresh-collections.py` and `next-collection.py` together
with the new ingest binary. The standard deployment copies all three and stops
both collector container names plus the discovery worker before replacement.
Preserve all lock/cursor state and provider policy; no cron frequency or global
health reset is needed for cadence. Bulk discovery retains its separate15-minute
cron entry. Run all operator tests on Linux before rollout; seven existing
notification/disk tests are Linux-only.

### Daily LinkedIn job search and the $19 Apify plan

Automatic LinkedIn discovery uses `bebity/linkedin-jobs-scraper` when
`LINKEDIN_FEED_PROVIDER=apify` (the default) and `APIFY_TOKEN` is configured. The existing native guest-endpoint
search remains available with `LINKEDIN_FEED_PROVIDER=direct`. Apify search runs
at most once per rolling 24 hours, even across restarts and simultaneous workers.
Each batch searches the same technical keyword expression in Bangladesh and one
rotating Asian country plus one international country, at most 20 jobs per
country / 60 total, posted in the past
week. Bangladesh is always included and its results are ingested first, followed by
Asian jobs and then other international jobs. Valid foreign postings are retained. The second
market rotates through India, Singapore, Malaysia, Indonesia, Vietnam, Thailand,
the Philippines, Pakistan, Sri Lanka, Nepal, Japan, South Korea, Taiwan, UAE and
Saudi Arabia. The international slot rotates through the UK, US, Canada,
Australia, Germany, Netherlands, Ireland and New Zealand. This is a bounded discovery slice, not complete country coverage.

Search has a $0.10 actor charge cap, 180-second remote timeout, no paid start
retry, and no company/contact enrichment add-ons. It shares durable reservations
with automatic LinkedIn page/group collection: at most $0.50
per Bangladesh calendar day and $15 per UTC calendar month. The full maximum
charge is reserved before the paid start and never refunded automatically, even
if a request fails or the worker crashes. Every collection key has a 24-hour
cooldown. When a budget is exhausted, sources wait; adding more sources does not
increase the budget. Account usage is checked before every reservation, including
other actors and storage, and collection stops at the lower of $15 or the
account's actual limit. Usage-check failures stop collection. External social
post intake does not buy Apify runs and does not consume this budget.

The existing three LinkedIn sources plus the daily search reserve at most $0.40
per day / $12.40 over 31 days. More paid sources compete for the remaining budget;
it cannot guarantee daily coverage of an unlimited number of groups. The $15
reservation ceiling leaves $4 of the requested plan for platform fees. Storage,
other manual runs, and LLM extraction are not capped by actor-charge reservations.
Set Apify Console's **Billing / Limits / monthly usage limit to $19** as the
account-wide final stop; Starter includes pay-as-you-go and is not itself a hard
$19 spending limit. The worker never raises that account limit automatically.

For an upgrade on the same Apify account, retain its token. For a different
account, replace `APIFY_TOKEN` securely in `/opt/hero-jobs/.env`; do not commit or
paste it into chat. The app and tools both use that environment file. Recreate
the app after changing credentials; scheduled one-shot tools pick up changes on
their next run. Verify `/v2/users/me` and `/v2/users/me/limits` securely before a
bounded live test. On December 16 the replacement token was verified against a Starter account
with the account-wide monthly usage limit already set to $19. A bounded regional
search is required for live acceptance after any credential or actor change.

### Facebook uses Museboard push only

Facebook API/Apify scraping has been removed. `ingest facebook` is a safe no-op,
Facebook is excluded from the scraping rotation, and new/existing Facebook
sources use `collection_method=external`. `APIFY_TOKEN` continues to serve
LinkedIn only. Old `FACEBOOK_APIFY_*` settings cannot start outbound collection.

Keep the existing `process-social-posts.sh` cron and inbound social intake routes:
Museboard submissions, source grants, keys, review state and extraction remain
active. Pausing a source still controls its inbound acceptance.
