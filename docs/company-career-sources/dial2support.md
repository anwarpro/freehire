# Dial2Support career source

Use [the reviewed configuration](dial2support.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **7 active / 0 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://dial2support.com/career).
Input-company provenance: `dial2support` (Dial2Support).

Chrome displays seven distinct role-detail links; workplace Savar DOHS. Full structured descriptions and historical posting dates are audited. Finance/HR/admin is a cross-function operations role; telesales maps to sales from full duties.

Published finance/HR/administration duties span cross-function business operations. Telesales duties are sales. Full descriptions and original dates are retained through matching structured metadata. Published labels are interpreted by the reviewer from full duties; this is source-specific curation, not a global dictionary alias.

7 current role(s) do not establish a workplace/eligibility country; retain unknown geography instead of assigning headquarters to remote jobs.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
