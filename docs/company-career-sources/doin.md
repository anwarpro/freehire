# Doin career source

Use [the reviewed configuration](doin.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **0 active / 1 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://doin.tech/career/).
Input-company provenance: `doin` (Doin).

Dhaka employer career page; linked role detail publishes Apply by 28/09/2026 and must remain expired.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
