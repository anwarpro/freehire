# Homepage jobs from Bangladeshi employers

The homepage requires both `countries=bd` and the reviewed employer slugs in the existing curated filter collection
`bangladeshi-employers`. Job location/remote eligibility is not employer nationality.
Unknown employers, overseas employers advertising Bangladesh-eligible remote work,
and employers with only a local subsidiary are not automatically admitted.

Company `hq_country` was empty across the production catalogue during the
2026-12-19 audit. Until authoritative company identity data is populated, use the
existing frontend filter collection, not a guessed nationality or a new
parallel company registry. This is a conservative reviewed subset, not a claim
that all Bangladeshi employers have been identified. Fewer than twelve matches
stay fewer; there is no fallback to foreign employers.

## Membership evidence reviewed 2026-12-19

| Canonical company slug | Evidence |
| --- | --- |
| `aci` | [Company profile](https://www.aci-bd.com/about-us/company-profile.html): Bangladesh company; local management acquired the business in 1992. |
| `ati` | [About ATI](https://www.atilimited.net/about): local founder/management and Dhaka company address. |
| `bdjobs-com` | [About Bdjobs](https://bdjobs.com/about/): Bangladesh-founded company and Dhaka company address; only its own employer slug is admitted, not every job sourced from Bdjobs. |
| `brac` | [Headquarters](https://www.brac.net/get-involved/contact-us/): Dhaka headquarters. |
| `brain-station-23` | [Company offices](https://brainstation-23.com/one-pager/) and [issuer prospectus](https://ucb-investment.com/download/Draft%20Prospectus%20-%20Brain%20Station%2023%20IQIO%20%2815%20December%202025%29.pdf): Bangladesh issuer and Dhaka registered address. |
| `fronture-technologies` | [Company history](https://fronturetech.com/about/): founded in Dhaka in 2009 and local company history. |
| `riseup-labs` | [Company FAQ](https://riseuplabs.com/faqs/): explicitly headquartered in Bangladesh. |

Review employer identity and primary evidence before adding its canonical slug to
`web/src/lib/collections.ts`. A Bangladesh job, a `.bd` name, a local
mailing address, or membership of a job-source shortlist alone is insufficient.
Foreign-company country suffixes and unknown-company vacancies are not included.
Keep the evidence table current when membership changes.

## Selection and ordering

The existing search API selects each level in order: intern, junior, middle,
senior, lead, staff, principal, c_level, then unspecified. Within a level the
tech/IT roles precede sales/marketing, and the existing `posted_at` descending
sort applies inside each group. General HR, finance, supply-chain and unknown
categories are excluded. Homepage focus categories use the existing vocabulary
and are defined in `web/src/lib/homeJobScope.ts`. Select at most twelve in total,
querying the next level only when there is room. This selects junior jobs across
the scoped catalogue before limiting; sorting only the newest twelve would lose
older junior openings. No job-title guessing changes a vacancy's level.

The server checks returned employer slug, country, open state, category and level again. If a
search filter is temporarily ignored, ineligible rows are dropped. A failed
search leaves the existing unavailable state; no broad fallback is permitted.
No work-mode restriction is applied: domestic onsite, hybrid and remote jobs are
eligible. View all jobs preserves employer identities, Bangladesh eligibility and tech/sales/marketing category scope;
the full feed uses its existing newest-first ordering and controls.

## Delivery and verification

The collection uses the existing `company_slug` OR filter directly. New vacancies
from reviewed employers are eligible immediately through ordinary ingestion and
indexing: no per-job tag propagation, collection-import worker, database write,
new search setting, backend deployment or index rebuild is required.

The same collection defines the homepage scope, its View all link and the public
`/collections/bangladeshi-employers` page. It uses a comma-separated scalar because
collection scope currently pins one string per facet; the search API already
splits that scalar into ORed employer slugs.

Implementation or PR completion is not deployment. Verify real search results
exclude foreign Bangladesh-remote jobs, retain domestic remote jobs, and appear
in seniority/date order. Verify the View all scope and record production evidence
in the workspace task tracker.
