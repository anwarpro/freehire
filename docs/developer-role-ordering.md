# Relevant developer roles first

The homepage, View all, experience shortcuts and default `/jobs` browsing/search
request `sort=developer`. The API's omitted-sort compatibility behavior stays
newest without text and relevance with text. `sort=relevance` explicitly selects
text ranking; existing date, view and profile-match choices remain available.

## Role policy

Frontend, backend and fullstack categories receive priority, even without a
known technology stack. Otherwise a software-development category (or an
unclassified developer/engineer title) needs React, Next.js, Node.js, TypeScript
or Python evidence from the title or normalized skills. MERN developer/engineer
titles qualify without extracting all four stack components. Existing title and
skill dictionaries resolve aliases. Explicit React Native titles take precedence
over an outdated web category. Those titles and other
categories such as mobile, analytics, ML, QA, DevOps, sales and education are not
promoted by a shared language token.

This is broad role affinity, independent of syllabus coverage, curriculum
projection versions and human curriculum reviews. Existing badges retain their
meaning. Generic frontend/backend/fullstack roles in other stacks also qualify;
an otherwise generic Java/Go software engineer stays in the later group unless
it has one of the named technology signals. Matching a role is not a guarantee
of student eligibility. The policy uses indexed normalized data, so mistaken or
incomplete source classifications/skills remain a data-quality limitation.

The order is role priority, then intern/junior/middle/senior/lead/staff/principal/
c_level/unspecified, then effective posting date descending and internal ID
ascending. Unknown levels stay last. Jobs appear once even with multiple relevant
signals. `order=desc` does not reverse this named compound policy.

All filtering happens before pagination. Homepage employer/Bangladesh/category
scope stays unchanged. Experience shortcuts filter only the chosen seniority
and do not inherit the homepage's narrower employer collection. Their counts
retain that destination scope. Newest, Relevance, Most viewed and Best match are
manual alternatives. Explicit selections survive search/filter edits; reload
and pagination resolve the same default in SSR and the API client. Saved-search
identity excludes sort as before.

## Indexing and rollout

`search.FromJob` computes two index-only fields, `developer_priority` and
`seniority_rank`, on every ordinary index write. They always serialize, including
zero, so job edits overwrite prior ranks. Their inputs already participate in
the ingestion content hash (title, skills, category, seniority). No database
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

Unit tests cover positive/negative role cases, all levels, index serialization,
rank edits, API compound sorting, client/SSR defaults and manual sort selection.
The real Meilisearch suite exercises global multi-page ordering, date/ID ties,
query-ranking precedence, seniority/country filtering and index updates.
Homepage component/loader tests cover experience links, shared View all scope,
pagination and visibility guards. Browser acceptance and release evidence are
tracked separately in the workspace `JOB_ANALYSIS_TASKS.md`.
