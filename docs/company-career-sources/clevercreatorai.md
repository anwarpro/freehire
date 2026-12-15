# CleverCreator AI career source

Use [the reviewed configuration](clevercreatorai.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **8 active / 0 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://clevercreator.ai/careers).
Input-company provenance: `clevercreatorai` (Clever Creator Ai / Clever Creator AI).

Chrome shows eight roles, including Bangladesh, Pakistan, Central Asia, UAE and global/USA&Bangladesh eligibility. Full HTML descriptions exceed the short structured summaries; retain structured dates and published locations, do not assign Bangladesh to all roles. Ambassador duties are explicitly marketing/community promotion.

Campus Ambassador duties explicitly involve AI-product promotion, campus workshops, community outreach and marketing; map only the four exact employer role labels to marketing. Published labels are interpreted by the reviewer from full duties; this is source-specific curation, not a global dictionary alias.

5 current role(s) do not establish a workplace/eligibility country; retain unknown geography instead of assigning headquarters to remote jobs.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
