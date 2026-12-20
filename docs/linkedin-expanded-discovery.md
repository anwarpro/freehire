# Bounded LinkedIn role and historical discovery

The previous daily search sampled one combined keyword, three markets and the last
seven days: 60 rows, with only 20 allocated to Bangladesh. It missed older listed
vacancies and gave full-stack, junior and internship roles no independent slice.

The existing paid collector now uses twelve explicit LinkedIn search URLs, ten
results per URL and a global 120-item cap. Five Bangladesh role families each have
a seven-day/newest slice and an all-age/relevance slice: full-stack (including
hyphenated/MERN/MEAN forms), frontend, backend, junior/entry-level and technology
internship/trainee. The remaining two searches retain rotating Asian and
international markets. Thus Bangladesh can contribute up to 100 rows rather than
20 without letting the first role or foreign market spend the whole item budget.
Results can overlap or be fewer than their bounds; this is discovery, not an
exhaustive mirror of LinkedIn's personalized search.

All-age searches omit the posting-age filter; they do not label old jobs closed.
Explicit CLOSED rows remain excluded, native identities deduplicate, incomplete
employers/bodies stay unreadable and source publication dates are preserved.
Search presence is current source evidence; the collector does not independently
certify that every employer will still accept applications. Existing LinkedIn
liveness handling remains responsible for later removal signals. A bounded search
never licenses closing unseen vacancies.

The actor's base contract is reused without company/contact enrichment. Start URLs
use structured `{ "url": "..." }` entries required by Apify's
[request-list input format](https://docs.apify.com/actors/development/actor-definition/input-schema/specification/v1),
not bare strings; the request test decodes that shape explicitly. Each run
has a $0.20 charge maximum, 120 output items, a 180-second remote timeout, no paid
start retries and an oversized-output sentinel. At the current highest base event
price, 120 rows cost $0.18 before actor-start overhead; actor/account prices must
still be monitored. The existing durable `linkedin-job-search` reservation key and
24-hour guard are unchanged. Shared limits stay $1 per Dhaka day and $15 per UTC
month; no credentials, cookies, schema, feed subscriptions or overall budget
increase is introduced. Ordinary configured maxima are $0.20 Jobs search plus
three $0.10 source runs and three $0.10 social feeds, totaling $0.80 before other
uses of the same ledger. The ledger can defer a run when other reservations have
already consumed the remaining allowance.

Validation covers every role's independent recent/all-age allocation, safe URL
construction, old source dates, explicit closed rows, deduplication, malformed
identities, partial metadata, paid item/charge bounds, and a real PostgreSQL test
that fits the larger reservation alongside other providers while rejecting
additional spending and same-day repeats. Production deployment and real recovery
receipts are tracked separately in the workspace task ledger.
