# Relevant developer roles first

The homepage's Bangladeshi-employer feed and its View all destination require
`developer_roles_only=true`, then use `sort=developer` across the full filtered
result before pagination. Within this developer-only set, intern/junior/middle/
senior/lead/staff/principal/c_level/unspecified order leads; posting date descending
and ID ascending resolve ties. Other role families do not fill homepage slots.
Home and View all omit the legacy category intersection: positive indexed role
evidence remains valid when a source category is missing. The broader curated
collection can still expose its own category scope separately.

Experience shortcuts and default `/jobs` browsing/search request `sort=developer`.
The API's omitted-sort compatibility behavior stays
newest without text and relevance with text. `sort=relevance` explicitly selects
text ranking; existing date, view and profile-match choices remain available.

## Role policy

Priority requires a named frontend/backend/fullstack role, or a developer/engineer
title explicitly naming MERN, React, Next.js, Node.js, TypeScript or Python.
Existing title/skill alias dictionaries resolve spelling and punctuation.

A generic software/web/application development title can also establish the role
when normalized skills establish a web stack: React, Next.js, Node.js or TypeScript.
For example Software Engineer with React or Senior Software Developer with
Node.js/Next.js/TypeScript qualifies. Stored category alone, a bare technology
mention or a generic title without relevant stack evidence is insufficient.
Generic Python-only software titles retain their previous non-web priority;
explicit Python developer titles still qualify under the named-role policy.

Support, implementation, automation and non-development title contexts do not
become web-development roles through shared stack skills. Explicit React Native
and mobile title categories stay excluded, even with stale stored web categories.
For a generic title, mobile-stack evidence with only React/TypeScript does not
establish web work; Node.js/Next.js runtime evidence is needed. QA, analytics,
DevOps, sales and education titles remain excluded. A named .NET fullstack or
Go backend developer still qualifies through its explicit web role.

This is role affinity, independent of syllabus coverage, curriculum projection
versions and human reviews. Badges and source labels are unchanged. Matching a
role does not guarantee student eligibility. Ambiguous or incomplete titles may
remain in the later group until the source explicitly identifies the role.

The order is role priority, then intern/junior/middle/senior/lead/staff/principal/
c_level/unspecified, then effective posting date descending and internal ID
ascending. Unknown levels stay last. Jobs appear once even with multiple relevant
signals. `order=desc` does not reverse this named compound policy.

All filtering happens before pagination. Homepage reviewed-employer/Bangladesh scope stays unchanged. Its developer-only
feed and View all share the same junior-first query; category is not an additional
AND gate that can discard a proven role with missing category.
Experience shortcuts filter only the chosen seniority
and do not inherit the homepage's narrower employer collection. Their counts
retain that destination scope. Newest, Relevance, Most viewed and Best match are
manual alternatives. Explicit selections survive search/filter edits; reload
and pagination resolve the same default in SSR and the API client. Saved-search
identity excludes sort as before.

## Named-role filtering

`developer_roles_only=true` selects indexed `developer_priority = 0`. It reuses
the same title/context plus skill-evidence policy above; a technology token in
a non-development posting is insufficient. False/omitted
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
zero, so job edits overwrite prior ranks. Their inputs (title, normalized skills and seniority) already participate in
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

Unit tests cover named roles, generic development titles with stack evidence,
non-development/mobile false positives, skill-only rank updates, stale stored
web categories, all levels, index serialization,
rank edits, API compound sorting, client/SSR defaults and manual sort selection.
The real Meilisearch suite exercises global multi-page ordering, date/ID ties,
query-ranking precedence, seniority/country filtering and index updates.
Homepage component/loader tests cover experience links, shared View all scope,
pagination and visibility guards. Browser acceptance and release evidence are
tracked separately in the workspace `JOB_ANALYSIS_TASKS.md`.

## Updating the derived role policy

Existing index documents keep the former rank until refreshed. Update every
active index writer to the candidate derivation, then run the existing full
rebuild with that candidate after checking disk capacity and the serial task
queue. The unchanged field names/settings keep older API reads compatible while
writers and documents are refreshed. Do not leave an older scheduled writer that
can restore stale title-only ranks. Verify known stack-evidence positives and
non-development negatives in the real API before enabling/releasing the updated
home query, then accept every live page and View all destination.

No new filterable/sortable attribute or schema is introduced. An implementation,
local fixture browser or a PR is not a production reindex or a shipped fix. The
old live index cannot validate the new eligibility. Required role-filter errors
remain fail-closed; do not fall back to an unfiltered query.
