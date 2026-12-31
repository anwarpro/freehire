# Duplicate vacancy correction

The reported ATI Limited search returned eleven jobs, including five copies of
Junior Oracle Application Developer and five copies of Mid-Level Oracle
Application Developer. Those ten records describe two vacancies. Public source
text and URLs are captured in the jobdedup regression fixture.

The exact role fingerprint changes when sources add an introduction or truncate
paragraphs. Full reindex's optional fuzzy pass recognized most Facebook copies,
but it was absent from incremental indexing, and LinkedIn excerpts scored below
the existing 0.9 Jaccard threshold.

## Behavior

The existing bounded fuzzy reconciler is shared by full reindex and incremental
search indexing. Before building a wave's documents, reconcile each distinct
nonempty company, then reload its claimed rows and omit duplicates. Original rows,
public slugs, descriptions and application/source URLs remain intact. The
existing copies API resolves the duplicate closure, including the retained links.

Title buckets preserve shift, specialty and seniority qualifiers. A trailing
clause is removed only when the location dictionary recognizes it and the
posting's own location also states it. This preserves verified per-city variants
without collapsing Day Shift and Overnight Shift vacancies.

The original 0.9 Jaccard rule remains. A second path recognizes substantial
excerpts only within a company/title bucket and with:

- Identical full titles after case and whitespace folding.
- A shared published application mailbox.
- At least 60 meaningful distinct words in the shorter description.
- At least 97% containment and 0.65 Jaccard overlap.
- No conflicting known minimum required experience on either matching path.

Neither email alone nor a title alone merges jobs. Junior and Mid-Level remain
separate. Private rows cannot become public owners. Existing marker ownership,
minimum-ID election and bounded bucket sizes are retained. Marker writes enqueue
copy removals, released rows, and affected canonical owners so merged geography
also refreshes when only a new copy was in the wave. Removal uses the ordinary
worker cycle; a full rebuild is unnecessary for each new copy. Removal waves
re-elect surviving copies when a canonical closes, so unclaimable duplicates do
not wait for a full rebuild to return. Experience and contact evidence are parsed
once per posting rather than once per pair.

## Verification

Run:

```sh
go test ./internal/job/jobdedup ./internal/platform/db ./cmd/reindex ./cmd/search-drain
go test -tags=integration ./internal/job/jobdedup ./cmd/search-drain
```

Regression coverage includes the ten real descriptions becoming two roles;
short excerpts with mismatched/missing contacts, conflicting experience or
insufficient evidence; high-Jaccard experience conflicts; private owner
exclusion; marker idempotence; ordinary-cycle closed-owner replacement; retained source links; and incremental search publishing only the
two distinct roles. Existing fuzzy tests moved with the shared reconciler.

## Release acceptance (pending)

This change is not deployed merely because these tests pass. After merge and
worker rollout, run the existing `REINDEX_DEDUP_ONLY=1` reindex mode to repair
historical markers, followed by the normal search drain for removals and owner
updates. This is an operator action, not a schema migration. Inspect catalogue
size/runtime and worker concurrency before scheduling the full historical pass.
A bounded ATI pilot can instead enqueue its canonical rows using the existing
search outbox and let the normal worker reconcile that company.

Verify public ATI search contains two ATI roles, preserves the unrelated search
control, retains source/application links and detail URLs, and has correct totals
and pagination. Check repeated import and an ordinary worker cycle do not restore
copies. Record deployment and live evidence separately from PR completion.
