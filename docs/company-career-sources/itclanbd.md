# ITclan BD career source

Use [the reviewed configuration](itclanbd.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **0 active / 0 expired or closed**.
Provider: `easyjobs`. Source: [official hiring entry](https://itclan.easy.jobs/).
Input-company provenance: `itclanbd` (ITclan BD).

Official employer-linked Easy.jobs board renders ITclan BD branding without role cards. Native API successfully verifies empty inventory; browser alone does not establish completeness.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
