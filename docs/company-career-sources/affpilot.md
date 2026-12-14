# Affpilot career source

Use [the reviewed configuration](affpilot.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **9 active / 0 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://affpilot.com/career/).
Input-company provenance: `affpilot` (Affpilot).

Nine distinct current role links; junior software link redirects to the employer backend-engineer detail. No deadline shown on audited details.

Partner outreach/development is sales; paid Facebook/Google campaign management is marketing. Published labels are interpreted by the reviewer from full duties; this is source-specific curation, not a global dictionary alias.

1 current role(s) do not establish a workplace/eligibility country; retain unknown geography instead of assigning headquarters to remote jobs.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
