# 6sense HQ career source

Use [the reviewed configuration](6sensetechnologies.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **0 active / 0 expired or closed**.
Provider: `dover`. Source: [official hiring entry](https://app.dover.com/jobs/6sensehq).
Input-company provenance: `6sensetechnologies` (6sense Technologies).

Official employer-linked Dover board identifies 6sense HQ Limited in Banasree, Dhaka. Redirects to jobs.dover.com/6sensehq?src=app; native API is authoritative for empty inventory.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
