# WPXPO career source

Use [the reviewed configuration](wpxpo.json) with the existing moderator
career-page Preview/Enable API. This file is a deployment input, not a second
collector implementation. Merging it does not activate a production source.

Verified on 2026-12-15 (Asia/Dhaka), using public employer pages in Chrome and the
real collector Preview: **0 active / 2 expired or closed**.
Provider: `careerpage`. Source: [official hiring entry](https://www.wpxpo.com/career/).
Input-company provenance: `wpxpo` (WPXPO).

Chrome verified two full job templates with Shyamoli, Dhaka workplaces and Last Date 28 Feb 2026. Career list explicitly labels both Expired. Collector must retain zero current vacancies and monitor future roles using the verified templates.

Full role descriptions and original detail URLs were checked. Published expiry
and closed notices take precedence over career-list cards. Unpublished deadlines
remain unknown. Empty inventory is not a failed request or a general CV form.

Source identity and duplicate checks use the existing catalogue and ingestion
pipeline. After Enable, verify saved configuration/source reference, successful
board-scoped collection, expired-role exclusion and public search. Runtime board
ids and acceptance results are recorded in the project task tracker.
