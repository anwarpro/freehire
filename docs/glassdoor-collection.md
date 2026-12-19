# Glassdoor job collection

This adapter reads a bounded search through [bebity/glassdoor-jobs-scraper](https://apify.com/bebity/glassdoor-jobs-scraper). It reuses the existing pipeline, source health, source facet, stable repeat-import identity, search outbox and durable shared Apify budget. It is separate from LinkedIn and from Google's own company-careers adapter.

Requires `APIFY_TOKEN` in the app and tools environment. A run reserves $0.10 in the existing shared daily/monthly budget **before** starting a paid actor. It requests at most 20 jobs, disables optional paid add-ons, applies a 180-second remote timeout, never retries a paid start, aborts a known unfinished run, and bounds dataset reads. Platform usage can cost extra; the existing account limit remains necessary. A refusal, malformed/empty dataset or missing description is reported as a failure. It never marks an unseen search result closed.

After review/merge, deploy the backend and tools (and frontend for the display label), register the board with the existing writer, and sync the existing provider allowlist:

```sh
docker compose run --rm -T --entrypoint /app/add-board tools --provider=glassdoor --company='Glassdoor' --apply
docker compose run --rm -T --entrypoint /app/ingest tools glassdoor
```

The existing general-source rotation then checks it automatically; the durable budget permits at most one charged attempt per 24 hours. Confirm the board health, worker log, search indexing and source-filtered jobs after the first real run. A merged adapter is not a live acceptance result.

Search settings: `GLASSDOOR_QUERY` (default `software engineer`) and `GLASSDOOR_LOCATION` (default `Remote`), on the US Glassdoor site, last seven days. Search location does not imply worldwide eligibility. Native `job_id`, the job link, employer, stated location and full HTML/plain description are retained; missing date/timezone is left unknown. An explicit `job_expired` row can close its matching native identity.

Validation: mapping and HTTP wire tests cover item/charge bounds, strict required fields, safe descriptions, repeat identity, credentials confined to headers and absence of a stale sweep. Real source-to-stored field parity and production scheduled acceptance remain required before marking shipped.
