# Indeed native-post reconciliation

A browser comparison of all twenty stored Indeed postings found identical titles
and full normalized descriptions, but one explicit expiry and seven employer
labels that differed from the API account names. The visible native header is the
review authority for those job-specific display labels. This does not merge
unrelated employers or infer names from descriptions/company URL slugs.

The adapter now consumes `isExpired`. A true value emits the existing Removed
marker only after the native ID and source-owned URL's `jk` agree. The normal
pipeline soft-closes that identity and atomically queues search removal. No record,
description, application or history is deleted. Search absence, refusal, empty
metadata or an identity mismatch cannot become an expiry. An explicit expiry wins
over a stale live duplicate within the same response.

The command passes at most twenty oldest-seen public native IDs alongside the
usual twenty discovery results, in the same actor call. Private intake, closed
rows and legacy/non-native IDs are excluded at the SQL boundary. Search and
tracked IDs together have a forty-item cap and overflow sentinel; the same $0.10
actor cap, shared $1/day, $15/month and source 24-hour key remain. Old jobs that
leave the discovery window are thus revisited without an unsafe unseen-job sweep.

`INDEED_COMPANY_DISPLAY_OVERRIDES` is an optional reviewed JSON object, bounded to
20 native IDs / 8 KiB. Each value has `provider` (the exact API account label) and
`display` (the visibly verified posting header), both nonempty and at most 200
bytes without controls. A correction applies only while that native ID still has
the expected provider label. A later different source label is left intact. No
job IDs or real employer corrections are hardcoded into the adapter. Review data
and original provider/native evidence live in the workspace audit, so the source
account name is not erased from the evidence. Unreviewed jobs retain source data.
These reviewed corrections need rechecking when the native display changes.

Validation covers expired rows without metadata, identity mismatch, mixed
live/expired copies, rejected unproven removals, label guards, run/item limits and
real PostgreSQL privacy/fairness/batch bounds. Production data correction and
native/detail/search comparisons are tracked separately from PR completion.
