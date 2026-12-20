# Relevant developer roles first

The homepage's Bangladeshi-employer feed and its View all destination first
restrict to the named developer-role family with `developer_roles_only=true`,
then use `sort=posted_at&order=desc` across that whole filtered result before
pagination. Seniority does not override date: a five-day senior posting precedes
a six-month junior posting. Other role families do not fill the homepage slots.

Experience shortcuts and default `/jobs` browsing/search request `sort=developer`.
The API's omitted-sort compatibility behavior stays
newest without text and relevance with text. `sort=relevance` explicitly selects
text ranking; existing date, view and profile-match choices remain available.

## Role policy

Priority requires a named role in the title: frontend, backend or fullstack
resolved by the existing title dictionary, or a developer/engineer title that
explicitly names MERN, React, Next.js, Node.js, TypeScript or Python. Existing
alias dictionaries resolve spelling and punctuation variants. Stored category
and normalized skills do not supply missing role evidence: a generic Software
Engineer II stays in the later group even with Python/React skills or a stored
frontend/backend/fullstack category. A title such as Software Engineer (React)
or Software Engineer — Backend explicitly identifies the role and qualifies.

Support and explicit React Native titles stay in the later group, including
when they carry a stale web category. Other non-development title categories
such as analytics, ML, QA, DevOps, sales and education are not promoted by a
shared technology token. A fullstack .NET or backend Go developer still qualifies
because the named role itself is relevant; an n8n automation developer with only
Python in its skill list does not.

This is role affinity, independent of syllabus coverage, curriculum projection
versions and human reviews. Badges and source labels are unchanged. Matching a
role does not guarantee student eligibility. Ambiguous or incomplete titles may
remain in the later group until the source explicitly identifies the role.

The order is role priority, then intern/junior/middle/senior/lead/staff/principal/
c_level/unspecified, then effective posting date descending and internal ID
ascending. Unknown levels stay last. Jobs appear once even with multiple relevant
signals. `order=desc` does not reverse this named compound policy.

All filtering happens before pagination. Homepage employer/Bangladesh/category
scope stays unchanged; its date-first feed and View all share one query.
Experience shortcuts filter only the chosen seniority
and do not inherit the homepage's narrower employer collection. Their counts
retain that destination scope. Newest, Relevance, Most viewed and Best match are
manual alternatives. Explicit selections survive search/filter edits; reload
and pagination resolve the same default in SSR and the API client. Saved-search
identity excludes sort as before.

## Named-role filtering

`developer_roles_only=true` selects indexed `developer_priority = 0`. It reuses
the same title policy above, rather than duplicating a title classifier or
matching any posting that mentions Python/React in its skills. False/omitted
values impose no role restriction. This filter is independent of sort and can
be combined with country, employer, category, dates and experience filters.

The client carries it through hydration, search edits, sorting, pagination,
reload and saved searches. A removable Developer roles chip and specialization
checkbox show the restriction. If the backend reports that it ignored the
required flag, the client shows unavailable. A search-engine rejection also
fails without the usual unfiltered retry, so a required role feed cannot widen.

Before releasing callers, add `developer_priority` to the complete existing
filterable-attribute list and await the settings task. All indexed jobs already
carry the rank from the previous full rebuild; no new document field, database
migration or job-data rebuild is needed. Update the scheduled reindex producer
so future rebuilds retain the setting, and the notification matcher binary so
saved-search alerts honor the new scalar filter.

## Indexing and rollout

`search.FromJob` computes two index-only fields, `developer_priority` and
`seniority_rank`, on every ordinary index write. They always serialize, including
zero, so job edits overwrite prior ranks. Their inputs (title and seniority) already participate in
the ingestion content hash. No database
migration, curriculum scan or paid model call is added. Policy changes require
a full rebuild; normal job edits use the existing search outbox. Existing paths
that do not enqueue an index update still become visible on the scheduled full
rebuild, as with other indexed facets.

The complete sortable list adds `developer_priority`, `seniority_rank` and `id`.
The `sort` ranking rule now precedes `words`, so explicit sorts order *all*
query-matching jobs rather than only jobs with the same matched-word count.
Unsorted relevance and vector requests retain their relevance rules. This
intentional index-wide change also makes explicit date/view/salary sorts strict
across partial query matches; operators should validate those alternatives.

Update every active index writer together: `reindex`, `search-drain` and the
server/link-import executables (including `resolve-url` if installed). An old
writer can otherwise create documents without ranks or preserve outdated ranks
when it updates a previously indexed document. Scheduled full rebuilds must also
use the candidate binary so they do not later replace the ranked index with an
older document shape.

Before enabling the new backend/frontend, run the existing full rebuild using
the candidate `cmd/reindex` binary. Its fresh index applies the complete settings
and computes both fields for every indexed job before atomic swap. Do not overlap
another reindex or company rebuild. Verify the rebuild succeeded and the live
index has the complete sortable/ranking settings and ranks on documents. A
settings-only patch is insufficient: existing documents have no ranks until
rebuilt. Then roll out the backend supporting `sort=developer` and the frontend
that requests it, and verify home, View all and every experience shortcut.

The old application remains compatible with the rebuilt index. For rollback,
restore the prior application/frontend and, if restoring prior text-vs-sort
precedence is needed, restore the complete previous ranking-rule list. Keep new
sortable attributes until no candidate caller needs them. This PR does not run
production reindexing, merge or deployment.

## Validation

Unit tests cover named roles, skill-only generic/support roles, stale stored
web categories, all levels, index serialization,
rank edits, API compound sorting, client/SSR defaults and manual sort selection.
The real Meilisearch suite exercises global multi-page ordering, date/ID ties,
query-ranking precedence, seniority/country filtering and index updates.
Homepage component/loader tests cover experience links, shared View all scope,
pagination and visibility guards. Browser acceptance and release evidence are
tracked separately in the workspace `JOB_ANALYSIS_TASKS.md`.
