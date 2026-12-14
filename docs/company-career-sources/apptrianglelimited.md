# Apptriangle Limited career source

Use [the reviewed configuration](apptrianglelimited.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **1 active / 8 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://www.apptriangle.com/career).
Input-company provenance: `apptrianglelimited` (Apptriangle Limited).

Nine distinct role links and Dhaka office identity; full role details verified separately.

1 current role(s) do not establish a workplace/eligibility country; retain unknown geography instead of assigning headquarters to remote jobs.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
