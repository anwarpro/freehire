# Alpha Net career source

Use [the reviewed configuration](alphanetbd.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **8 active / 0 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://www.alpha.net.bd/careers/).
Input-company provenance: `alphanetbd` (Alpha.net.bd).

Eight visible active roles, including extensionless PHP, PBX/SMS and Technical Support URLs. Eight additional expired cards exist in DOM with expired-card class. Selector now covers all active custom-card links and excludes expired-card.

Flutter development is mobile; PBX/SMS Executive duties explicitly cover computer/network maintenance and end-user hardware troubleshooting, mapped to IT support. Published labels are interpreted by the reviewer from full duties; this is source-specific curation, not a global dictionary alias.

7 current role(s) do not establish a workplace/eligibility country; retain unknown geography instead of assigning headquarters to remote jobs.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
