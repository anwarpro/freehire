# InovixaSoft career source

Use [the reviewed configuration](inovixasoft.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **6 active / 0 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://www.inovixasoft.com/careers).
Input-company provenance: `inovixasoft` (InovixaSoft).

Chrome confirms six full role links, Remote Worldwide eligibility, November/December2026 publication dates and advertised salary ranges. Full main content and source time datetime attributes are retained; no Bangladesh-only country is assigned to worldwide roles.

6 current role(s) do not establish a workplace/eligibility country; retain unknown geography instead of assigning headquarters to remote jobs.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
