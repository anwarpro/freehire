# Homepage jobs from Bangladeshi employers

The homepage requires both `countries=bd` and the reviewed employer slugs in the existing curated filter collection
`bangladeshi-employers`. Job location/remote eligibility is not employer nationality.
Unknown employers, overseas employers advertising Bangladesh-eligible remote work,
and employers with only a local subsidiary are not automatically admitted.

Company `hq_country` was empty across the production catalogue during the
2026-12-19 audit. Until authoritative company identity data is populated, use the
existing frontend filter collection, not a guessed nationality or a new
parallel company registry. The 2026-12-19 expansion audits previously reviewed/onboarded company identities,
retaining 38 admitted employers (39 explicitly reviewed slug spellings), 11
foreign/conflicting identities and 18 unresolved identities. Unreviewed imported
research candidates are not automatically promoted. This remains an evidence-backed
subset, not a claim that every employer in Bangladesh has been identified. Fewer than twelve matches
stay fewer; there is no fallback to foreign employers.

## Membership evidence reviewed 2026-12-19

The source of membership decisions is
[the employer audit data](../web/src/lib/data/domesticEmployers.json). It records
canonical slugs, primary sources, the review
date and a short basis for each decision. The existing frontend collection derives
its company filter from **approved** records only. Adding another imported name,
board or a new local job does not approve an employer.

Admission requires explicit domestic company identity, domestic incorporation,
or a principal/headquarters base in Bangladesh. A company may have overseas
client offices or a disclosed foreign registration while explicitly operating
from its Bangladesh headquarters. A foreign parent with only a local delivery
subsidiary is excluded; a newer explicit foreign HQ overrides an older Bangladesh
founding story. Conflicting or unresolved principal-entity information is not
admitted. Founder names, nationality guesses, `.bd` domains, local office
addresses and Bangladesh-eligible jobs are insufficient on their own.

| Approved employer | Canonical job identity | Primary evidence |
| --- | --- | --- |
| 6sense HQ | `6sense-hq` | [Company evidence](https://www.6sensehq.com/privacy-policy) |
| AB Bank | `ab-bank` | [Company evidence](https://abbl.com/background/) |
| Ab Nahid Agency | `ab-nahid-agency` | [Company evidence](https://abnahid.com/about) |
| ACI | `aci` | [Company evidence](https://www.aci-bd.com/about-us/company-profile.html) |
| Addie Soft Ltd. | `addie-soft` | [Company evidence](https://www.addiesoft.com/) |
| Adorsho praniSheba Limited | `adorsho-pranisheba` | [Company evidence](https://pranisheba.com.bd/finance-eng) |
| AdsFixter | `adsfixter` | [Company evidence](https://adsfixter.com/about-us) |
| AkijBashir Group | `akijbashir-group` | [Company evidence](https://akijbashir.com/about/) |
| AppifyDevs | `appifydevs` | [Company evidence](https://appifydevs.com/about) |
| Appifylab | `appifylab` | [Company evidence](https://www.appifylab.com/about-us) |
| Apptriangle Limited | `apptriangle` | [Company evidence](https://apptriangle.com/about-us) |
| ATI | `ati` | [Company evidence](https://www.atilimited.net/about) |
| Authlab | `authlab` | [Company evidence](https://authlab.io/terms-and-conditions/) |
| Bangla Puzzle Limited | `bangla-puzzle` | [Company evidence](https://banglapuzzle.com/public/about) |
| Bdjobs.com | `bdjobs-com` | [Company evidence](https://bdjobs.com/about/) |
| Boomdevs | `boomdevs` | [Company evidence](https://boomdevs.com/) |
| BRAC | `brac` | [Company evidence](https://www.brac.net/get-involved/contact-us/) |
| Brain Station 23 | `brain-station-23` | [Company evidence](https://brainstation-23.com/one-pager/) |
| Codexaa Limited | `codexaa` | [Company evidence](https://www.codexaa.com/terms) |
| Doin | `doin` | [Company evidence](https://career.doin.tech/job/ai-native-performance-marketing/) |
| Dream 71 Bangladesh | `dream-71-bangladesh`, `dream71-bangladesh` | [Company evidence](https://dream71.com/about/) |
| Dynamic Solution Innovators (DSi) | `dynamic-solution-innovators-dsi` | [Company evidence](https://www.dsinnovators.com/blog/engineering-leadership/top-software-companies-in-bangladesh-2026/) |
| EchoaSoft Ltd. | `echoasoft` | [Company evidence](https://echoasoft.com/terms-of-use/) |
| Elegance IT Solution | `elegance-it-solution` | [Company evidence](https://eleganceit.co/about) |
| Fronture Technologies | `fronture-technologies` | [Company evidence](https://fronturetech.com/about/) |
| Goinnovior Limited | `goinnovior` | [Company evidence](https://goinnovior.com/contact) |
| Inleads IT | `inleads-it` | [Company evidence](https://inleadsit.com/about/) |
| InovixaSoft | `inovixasoft` | [Company evidence](https://www.inovixasoft.com/) |
| ITclan BD | `itclan-bd` | [Company evidence](https://itclanbd.com/) |
| itcroc | `itcroc` | [Company evidence](https://itcroc.com/careers/) |
| Kaz Software | `kaz-software` | [Company evidence](https://www.kaz.com.bd/) |
| Ollyo | `ollyo` | [Company evidence](https://ollyo.com/press/) |
| Riseup Labs | `riseup-labs` | [Company evidence](https://riseuplabs.com/faqs/) |
| Skylark Soft Ltd. | `skylark-soft` | [Company evidence](https://www.skylarksoft.com/about) |
| Techearty | `techearty` | [Company evidence](https://techearty.com/about/) |
| Vivasoft Limited | `vivasoft` | [Company evidence](https://vivasoftltd.com/about-us/) |
| weDevs | `wedevs` | [Company evidence](https://community.wedevs.com/uniting-product-enthusiasts-at-product-enthusiasts-meetup-june23/) |
| WPXPO | `wpxpo` | [Company evidence](https://www.wpxpo.com/policy/privacy/) |

The audit also records every excluded/unresolved identity. Examples requiring
exclusion are Cefalo (Norwegian parent), SELISE (Zurich HQ), Mediusware (US origin
and conflicting local descriptions), Doodle (current Dubai HQ), and the unrelated
US `6sense` employer. Only the reviewed `6sense-hq` identity is admitted.

Review the principal employer identity and primary evidence before changing a
record to `approved`. Preserve rejected and unresolved records so later updates
do not quietly re-admit them. A source with no currently open jobs remains in the
approved cohort for future ordinary ingestion; this does not claim live coverage
for that source. Candidate imports awaiting research remain a separate backlog.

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
