# Doodle Inc. career source

Use [the reviewed configuration](doodleinc.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **5 active / 0 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://www.thedoodleinc.com/careers).
Input-company provenance: `doodleinc` (Doodle Inc.).

Chrome shows five distinct expandable roles with complete responsibilities/requirements; three Dhaka engineering roles and two USA/UK/Australia-restricted growth roles. Anchor identities are separate.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.

## Verified employer identity correction

The agency identifies itself as [Doodle Inc.](https://www.thedoodleinc.com/about).
Its domain and software-development business differ from the scheduling company
[Doodle](https://careers.doodle.com/), whose existing Himalayas posting already
uses the normalized `doodle` company group. The original unqualified source
configuration therefore requires correction before company-level acceptance.

Use the reviewed display label `Doodle Inc. (thedoodleinc.com)` with
`reviewed_company: true`. This is a verified-domain qualifier, not a legal rename
or a job-country default. The five role URLs, source IDs, original dates and
three Bangladesh/two USA-UK-Australia eligibility sets remain unchanged. Existing
rows are corrected through the normal ingestion pipeline, retaining database IDs
and public slugs. The unrelated scheduling-company posting is not re-keyed.

Pause the old source configuration, Enable this exact reviewed configuration,
update the candidate reference and run one board-scoped corrective collection.
Read back all five original IDs/slugs and verify that the qualified company search
contains only these roles, while the existing `doodle` search retains its old job.
