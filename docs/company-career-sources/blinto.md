# Blinto career source

Use [the reviewed configuration](blinto.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **4 active / 0 expired or closed**.
Provider: `easyjobs`. Source: [official hiring entry](https://blinto.easy.jobs/).
Input-company provenance: `blinto` (Blinto).

Official employer career discovery links four Blinto Easy.jobs roles. Chrome native board title identifies Blinto but its role cards did not render; the real native API verifies all four complete roles and deadlines, with Dhaka Bangladesh workplaces.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
