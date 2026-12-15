# Bangla Puzzle Limited career source

Use [the reviewed configuration](banglapuzzlelimited.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **0 active / 1 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://www.banglapuzzle.com/career).
Input-company provenance: `banglapuzzlelimited` (Bangla Puzzle Limited).

Chrome full Front-end Developer Intern detail shows Application Deadline25/07/2026, job duties/requirements and Agargaon Dhaka workplace; exclude the expired role.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
