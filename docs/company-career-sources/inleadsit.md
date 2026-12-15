# INLEADS IT career source

Use [the reviewed configuration](inleadsit.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **2 active / 0 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://inleadsit.com/careers/).
Input-company provenance: `inleadsit` (Inleads IT).

Chrome lists two full details. Both audited role texts explicitly identify Bogura; the fallback is grounded in the roles rather than the contact address. One deadline value is blank and the other explicitly Open until filled; neither receives an invented date.

Both existing role detail texts explicitly identify Bogura. Verified role-specific fallback is not a headquarters assumption; blank and Open until filled deadlines remain unknown. Published labels are interpreted by the reviewer from full duties; this is source-specific curation, not a global dictionary alias.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
