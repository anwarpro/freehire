# Company list import and review

Moderators open **Moderation → Company lists** (`/moderation?tab=companies`), select
a UTF-8 CSV and preview it before importing. This is a private candidate registry:
neither importing nor reviewing enables collection, fetches supplied URLs, changes
existing sources, or creates jobs.

## Accepted files

Both supplied formats are accepted, with columns in any order:

- Bangladesh: `District`, `Company Name`, `Website / Profile`, `Address`.
- Placements: `Company Name`, `Company Website`, `Facebook / LinkedIn URL`.

Headers are exact; unknown/duplicate headers, invalid UTF-8, NUL bytes, malformed
quoting/column counts, empty company names and oversized input reject the entire
file. Limits: 2 MB UTF-8, 10,000 data records, 4,096 bytes per field and 200
characters per company name. Company names must contain letters or numbers.
Unsupported/malformed URLs are retained as evidence for repair, never fetched.
CSV record numbers count nonempty CSV records, with the header as record 1;
quoted multiline fields remain one record.

The browser preserves the UTF-8 BOM and line endings. The server computes SHA-256
over those exact bytes. Reimporting identical bytes, even under another filename,
returns the existing batch without writes. A reordered or edited file is a new
batch. Concurrent imports serialize their hash check and write in one transaction.
There is no outbound-fetch or model dependency.

Original fields, filenames, hashes, record numbers, districts, names and all
supplied links remain available in the review panel. The importer does not replace
old fields with new file values. Names group by Unicode NFKC, case folding and
letters/numbers, retaining legal forms. This is a provisional review group, not a
verified employer identity or the catalogue's corporate-form-normalized slug.

## Review

Filter by status or search names, then open a group. The queue flags multiple
website hosts and hosts shared with another group. Details show up to 30 other
groups sharing hosts. Common hosting, sister companies, redirects and conflicting
domains require human judgment; supplied domains are not verified official sites.

Reviewers can edit the display name, notes and assessment (`imported`,
`needs_research`, `reviewed`, `ignored`), and optionally reference one existing
board, LinkedIn feed or Facebook group. Suggestions reuse the catalogue's
`normalize.CompanySlug`; source search permits finding references by name or URL.
Suggestions never assert the same identity. References do not enable, pause or
alter a collector. Facebook company Pages remain outside the existing group
registry and cannot be mislabeled as groups here.

Saving a review checks the loaded version, writes the decision and audit snapshot
in one transaction, and returns 409 on stale data. The UI retains a refused draft
and provides **Reload review**. New file evidence increments the affected group's
version and reopens a reviewed/ignored group as `needs_research`, retaining notes,
the previous review attribution and the existing source reference as historical
context. Import events identify the new batch; timestamps distinguish the previous
human assessment from new evidence. An unchanged byte-identical reimport does not
reopen anything. Recent history shows the last 20 events.

Ambiguous identities remain `needs_research`: this feature does not merge/split
catalogue employers or edit original rows. A `reviewed` assessment is not source
verification, collection acceptance or shipment. Career discovery and verified
source activation remain in the existing [company career workflow](bangladesh-company-careers.md).

Queue pagination uses 50 groups per page and an ID cursor. Provenance uses 100
records per request with a load-more cursor. The last 20 import batches are shown.
All endpoints require the existing moderator gate; ordinary staff membership is
not equivalent to the moderator account role.

## Deployment and validation

Apply migration `0225_company_source_candidates.sql` before updating the app/web.
It creates candidate/import/provenance/audit tables and references existing source
registries; no crawl configurations or existing source rows are changed. Deploy
through the existing [deployment workflow](../ops/hero-jobs/README.md). Rollback to
the old app can leave the additive tables intact. This feature has not been
deployed merely because a PR exists.

Automated checks cover permission gates on all routes, exact-byte idempotency,
concurrent imports, malformed-file atomicity, original fields, review history,
optimistic conflict handling, reference integrity, new-evidence reopening,
pagination and no changes to the crawl/job catalogues. UI tests cover preview
before import, BOM preservation, changed-file invalidation, blocked duplicate
imports, safe evidence links and refused-review draft preservation.

An optional integration-test environment variable, `COMPANY_SOURCE_CSV_DIR`, points
at a local directory containing the two supplied filenames. It imports them only
into the isolated test database and verifies 5,155 retained rows and 3,435 candidate
groups. The supplied files and their full contents are not committed to this repo.
