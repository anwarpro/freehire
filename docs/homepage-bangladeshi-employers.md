# Homepage jobs from Bangladeshi employers

The homepage requires both `countries=bd` and the reviewed employer slugs in the existing curated filter collection
`bangladeshi-employers`. Job location/remote eligibility is not employer nationality.
Unknown employers, overseas employers advertising Bangladesh-eligible remote work,
and employers with only a local subsidiary are not automatically admitted.

Company `hq_country` was empty across the production catalogue during the
2026-12-19 audit. Until authoritative company identity data is populated, use the
existing frontend filter collection, not a guessed nationality or a new
parallel company registry. The 2026-12-19 and 2026-12-20 reviews cover previously reviewed/onboarded employers
and eight targeted development-employer identities,
retaining 53 admitted employers (54 explicitly reviewed slug spellings), 13
foreign/conflicting identities and 9 unresolved identities after the development-employer
coverage review on 2026-12-20. The earlier review rechecked all 18 unresolved employers. Unreviewed imported
research candidates are not automatically promoted. This remains an evidence-backed
subset, not a claim that every employer in Bangladesh has been identified. Fewer than twelve matches
stay fewer; there is no fallback to foreign employers.

## Membership evidence reviewed 2026-12-19 and 2026-12-20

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
| 36 Holding Ltd. | `36-holding` | [Company evidence](https://36holding.org/) |
| 6sense HQ | `6sense-hq` | [Company evidence](https://www.6sensehq.com/privacy-policy) |
| A2-IT Ltd. | `a2-it` | [Company evidence](https://bd.linkedin.com/company/a2itlimited) |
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
| BluBird Interactive Ltd | `blubird-interactive` | [Company evidence](https://blubirdinteractive.com/) |
| Boomdevs | `boomdevs` | [Company evidence](https://boomdevs.com/) |
| BRAC | `brac` | [Company evidence](https://www.brac.net/get-involved/contact-us/) |
| Brain Station 23 | `brain-station-23` | [Company evidence](https://brainstation-23.com/one-pager/) |
| Code Config | `codeconfig` | [Company evidence](https://www.linkedin.com/company/codeconfig) |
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
| Laralink Limited | `laralink` | [Company evidence](https://uk.linkedin.com/company/laralink) |
| Octarnal | `octarnal` | [Company evidence](https://www.octarnal.com/) |
| Ollyo | `ollyo` | [Company evidence](https://ollyo.com/press/) |
| Riseup Labs | `riseup-labs` | [Company evidence](https://riseuplabs.com/faqs/) |
| Skylark Soft Ltd. | `skylark-soft` | [Company evidence](https://www.skylarksoft.com/about) |
| Techearty | `techearty` | [Company evidence](https://techearty.com/about/) |
| Vivasoft Limited | `vivasoft` | [Company evidence](https://vivasoftltd.com/about-us/) |
| W3S Cloud Technology | `w3s-cloud-technology` | [Company evidence](https://www.linkedin.com/company/w3scloud) |
| weDevs | `wedevs` | [Company evidence](https://community.wedevs.com/uniting-product-enthusiasts-at-product-enthusiasts-meetup-june23/) |
| WPXPO | `wpxpo` | [Company evidence](https://www.wpxpo.com/policy/privacy/) |
| Xirosoft | `xirosoft` | [Company evidence](https://bd.linkedin.com/company/xirosoft) |
| Dreekk Innovation | `dreekk-innovation` | [Company evidence](https://www.dreekkinnovation.com/blog/cost-to-hire-web-developer-2026) |
| ERA-InfoTech Limited | `era-infotech` | [Company evidence](https://www.linkedin.com/company/era-infotech-ltd/?originalSubdomain=bd) |
| Jubilee Technology | `jubilee-technology` | [Company evidence](https://www.linkedin.com/company/jubilee-technologies-ltd) |
| Next Solution Lab | `next-solution-lab` | [Company evidence](https://www.nextsolutionlab.com/about) |
| RajTech BD Limited | `rajtech-bd` | [Company evidence](https://rajtechbd.com/about/) |
| Sheba Technologies Limited | `sheba-technologies` | [Company evidence](https://bd.linkedin.com/company/sheba-technologies-ltd/) |
| Unova Software | `unova-software` | [Company evidence](https://www.linkedin.com/company/theunova) |

The audit also records every excluded/unresolved identity. Examples requiring
exclusion are Cefalo (Norwegian parent), SELISE (Zurich HQ), Mediusware (US origin
and conflicting local descriptions), Doodle (current Dubai HQ), and the unrelated
US `6sense` employer. Only the reviewed `6sense-hq` identity is admitted.

Review the principal employer identity and primary evidence before changing a
record to `approved`. Preserve rejected and unresolved records so later updates
do not quietly re-admit them. A source with no currently open jobs remains in the
approved cohort for future ordinary ingestion; this does not claim live coverage
for that source. Candidate imports awaiting research remain a separate backlog.

## Second review of the 18 unresolved employers

The second pass checks company-published professional profiles, legal disclosures,
trade-association records and brand/entity links in addition to official home and
about pages. A company profile is admission evidence only when the exact official
website, business identity and declared principal HQ match. A profile's HQ field
is distinct from its additional-office or employee-location fields. It is a
company statement, not a claim that a government incorporation record was obtained.
Indexed primary pages are identified as such when a direct fetch fails; a server
error is never bypassed and does not prove either nationality.

Eight now meet the existing rule. This adds the exact reviewed catalog slugs,
without adding aliases or changing seniority, technology categories or pagination:

| Employer | Additional company-level evidence |
| --- | --- |
| 36 Holding | Dhaka trade-licence disclosure, BACCO company membership and company-published Dhaka HQ agree. |
| A2-IT | Dhaka HQ profile matches the official company leadership, description and Mirpur employer identity; unrelated overseas A2IT brands remain separate. |
| BluBird Interactive | Company homepage names Dhaka as its base; legal operator, Bangladesh governing law and published Dhaka HQ agree. Direct server errors were supplemented by indexed primary pages. |
| CodeConfig | Exact company profile identifies Bangladesh HQ, corroborated by official Bangladesh legal terms. |
| Laralink | Official laralink.com links the company profile declaring Dhaka HQ. UK registration under the same legal name is not imported as a catalog alias or used as Bangladesh incorporation proof. |
| Octarnal | Own company homepage names Dhaka as its business base, corroborated by Bangladesh legal terms. |
| W3S Cloud Technology | Exact company profile declares Dhaka HQ. The official US entity/office disclosure is retained; admission is on the existing principal-HQ criterion, not Bangladesh incorporation. |
| Xirosoft | Official site links the company profile declaring Dhaka HQ. Listed UK/France offices do not override that principal-HQ statement. |

Laralink's UK registration/name overlap and W3S's US entity are disclosed in the
audit rather than silently omitted. Foreign registration alone is not a rejection
under the existing rule when an exact company identity explicitly names its
principal HQ in Bangladesh; a foreign parent, foreign principal HQ or unresolved
contradiction still prevents admission. This does not certify ownership, citizenship
or place of incorporation for every approved brand.

Two previously unresolved companies are now explicitly rejected: Clever Creator
AI declares NYC headquarters; TechFynite declares Leipzig headquarters and lists
Dhaka separately. Their local jobs/teams and third-party Bangladesh descriptions
cannot override the companies' own principal-HQ statements.

The other eight remain unresolved and excluded:

| Employer | Remaining principal-identity gap |
| --- | --- |
| Aqren.Dev | Company site/profile omit principal HQ/incorporation; an individual founder's Bangladesh location does not resolve the company. |
| BJIT | Bangladesh and Japan group entities are distinguished, but the shared catalog slug is not limited to the domestic principal. |
| Dial2Support | Savar HQ and BASIS membership exist, but disclosed Go Global parent/US LLC scope is not resolved. |
| InNeed Intelligent Cloud | A separate BD entity is documented, but the generic group identity and Texas-governed legal operator remain mixed. |
| Inovetix | Dhaka profile HQ conflicts with official dual USA/Bangladesh HQ information. |
| RedOrange | Shared group/technology identity is not isolated to the Bangladesh principal; unrelated Indian same-name entities are not aliases. |
| ShopUp | Historic local HQ does not isolate the catalog identity after the cross-border SILQ merger. |
| WPDeveloper/Startise | The catalog slug represents Startise; domestic hiring and historic subsidiary stories do not establish the current parent's principal HQ. |

Each decision and its source URLs are retained in the audit data, including the
remaining exclusions. The original 38 approvals and 11 rejections are unchanged.

## Development-employer coverage review — 2026-12-20

Review the actual hiring employer behind the new development vacancies, rather
than admitting every Bangladesh-eligible search result. Seven additional exact
catalog identities meet the existing principal-HQ rule: Dreekk Innovation,
ERA-InfoTech, Jubilee Technology, Next Solution Lab, RajTech BD, Sheba Technologies
and Unova Software. Their dated audit records link company-published HQ/business
statements and identity corroboration. Overseas clients and branches do not
replace the hiring company; disclosed parent identity is checked where present.

The catalog's Unova Software job supplies the exact unova.bd site and recruitment
email, matching the company's Dhaka-HQ profile. Unrelated Unova businesses and the
generic `unova` slug are not aliases. Similarly named foreign Jubilee companies
are not admitted. Unisoft Systems Limited is a real domestic company, but the
catalog's singular `unisoft-system` identity has no verified source/domain bridge
and remains unresolved. The original 46 approvals and 13 foreign/conflicting
rejections are unchanged; previous unresolved identities remain excluded.

This membership feature is independent of role matching. Its exact employer
scope reaches home, View all and the collection through existing functionality.
Strong title evidence with a missing category (the Dreekk MERN vacancy) still
needs the separate developer-role/category correction before appearing on the
homepage. Admission alone does not manufacture an eligible vacancy or change
rank, category, seniority, source data or ingestion behavior.

## Selection and ordering

The homepage and View all require indexed developer-role evidence and use the
existing developer sort. Within this filtered family, intern/junior comes before
middle/senior/lead/staff/principal/c_level/unspecified; newest effective date then
stable ID break ties. See [the shared role policy](developer-role-ordering.md)
for title/context plus normalized stack evidence and non-development exclusions.
A generic software title with actual Node.js/Next.js/React/TypeScript skills can
qualify; a support or sales role with those tokens cannot.

The homepage omits the collection's broader category intersection. A missing
source category cannot veto positive indexed developer-role evidence. The
mandatory role filter is enforced before counts, ordering and pagination; the
API client fails closed if that required filter is reported ignored. The server
retains employer, Bangladesh eligibility, open-state and duplicate guards. No
frontend title classifier or after-limit relevance sorting is added.

Both surfaces use the same scoped query and 12-job homepage pages. No work-mode
restriction excludes domestic onsite/hybrid/remote opportunities. Empty or failed
search never falls back to foreign employers or unrelated roles. Manual full-feed
sort choices remain available, retaining the role/employer/country restrictions.
The public collection keeps its broader tech/IT/sales/marketing category scope;
it is not silently redefined as a developer-only collection.

## Delivery and verification

The collection uses the existing `company_slug` OR filter directly. New vacancies
from reviewed employers are eligible immediately through ordinary ingestion and
indexing. Changing employer membership requires no per-job tag propagation or
collection-import worker. The developer sort itself requires the settings and
document rebuild described in its rollout documentation.

The same collection defines the homepage scope, its View all link and the public
`/collections/bangladeshi-employers` page. It uses a comma-separated scalar because
collection scope currently pins one string per facet; the search API already
splits that scalar into ORed employer slugs.

Implementation or PR completion is not deployment. Verify real search results
exclude foreign Bangladesh-remote jobs, retain domestic remote jobs, and appear
in seniority/date order after refreshed indexed role evidence. Verify the View all scope and record production evidence
in the workspace task tracker.
