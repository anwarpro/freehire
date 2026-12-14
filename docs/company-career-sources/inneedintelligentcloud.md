# InNeed Intelligent Cloud career source

Use [the reviewed configuration](inneedintelligentcloud.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **1 active / 0 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://careers.inneedcloud.com/job-posts).
Input-company provenance: `inneedintelligentcloud` (InNeed Intelligent Cloud).

ERP Solutions Engineer has Application closed: October 31, 2026 and a disabled Apply button. Research Analyst is Open Until Filled with one live detail link; only the enabled role link is selected.

The Research Analyst conducts product/user discovery, interviews and structured workflow/requirements synthesis, mapped to business analysis; the employer explicitly says it is not sales. Published labels are interpreted by the reviewer from full duties; this is source-specific curation, not a global dictionary alias.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
