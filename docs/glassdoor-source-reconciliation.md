# Glassdoor source reconciliation

The bounded vendor search still costs at most $0.10 per admitted daily run, under
the shared $1/day and $15/month reservation guards. Absence from a search never
closes a job. Unreadable source rows remain unreadable.

Glassdoor's visible employer brand can differ from the vendor's legal/account
name. A live posting can also change before the vendor refreshes its cached body.
Operators may configure `GLASSDOOR_POSTING_OVERRIDES` as a JSON object with at most
20 native job IDs and 64 KiB total. Each value contains `provider` (exact vendor
company label) and `display` (reviewed live employer header), each 1–200 bytes.
No real employer or native ID is hardcoded in the collector.

A reviewed description correction additionally requires
`expected_description_sha256` (lowercase SHA-256 of the sanitized vendor HTML)
and `description` (full live description HTML, at most 32 KiB). Both must be
present. The replacement is sanitized before use and applies only when both the
provider company and original body digest match. A new vendor body passes through
unchanged. Keep native URL, review time, old/new comparison and source evidence in
the operator audit; re-audit corrections when the native posting changes.

These corrections retain source identity, title, location and stable public URL.
They do not infer expiry, merge companies globally, increase paid requests, or
make an incomplete source body publishable. Invalid configuration fails before a
paid request. Source taxonomy remains usable without credentials or configuration.
