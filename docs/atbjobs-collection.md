# atB Jobs direct collection

The `atbjobs` adapter reads the same public search index used by [atB job search](https://www.atb-jobs.com/search/jobs). The verified 19 December 2026 response declared 127 published postings over five pages (30/30/30/30/7), with 127 distinct `post_id` values and a description for each.

The adapter keeps the native post ID, source job URL, title, employer, district, description and separate requirements. It maps stated workplace/employment type, minimum experience and supported monthly BDT pay. Posting timestamps have no timezone, so only the publication date is retained. Application deadlines extend through the end of the Bangladesh calendar day. The full search total must remain unchanged during pagination and every row must be readable; a duplicate, failed later page, missing total or page-budget overflow fails the run. A failed or changing search never returns a partial catalogue or closes unseen jobs.

After deployment, add its board through the existing writer:

```sh
docker compose run --rm -T --entrypoint /app/add-board tools --provider=atbjobs --company='atB Jobs' --apply
docker compose run --rm -T --entrypoint /app/ingest tools atbjobs
```

The existing provider allowlist/rotation includes `atbjobs`. Confirm board health, the worker log, search indexing and source-filtered job results after the first production run. This is a direct, keyless source and does not spend Apify credit.

Validation: field-mapping and pagination regressions pass, including late refusal and changing totals. A local-only comparison of all 127 real source rows confirmed the exact mapped IDs, titles, employers, sanitized descriptions and requirements. That probe did not write production jobs. Merge, deployment and scheduled acceptance are separate milestones.
