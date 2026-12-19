# Homepage job pagination

The existing homepage employer/category policy stays unchanged. The homepage
shows twelve jobs per page, with real SSR links using `?jobs_page=N` and an anchor
back to the job section. Browser back/forward, reload, keyboard navigation and
no-JavaScript access all retain the requested page. The existing `Pagination`
component and page-number helpers are reused; their default `page` parameter and
behaviour remain unchanged for the job, company and collection feeds.

`/?page=N` remains a legacy job-feed URL and redirects to `/jobs?page=N`.
`jobs_page` alone stays on home; combining it with actual search filters still
uses the existing legacy redirect. Tracking and auth parameters survive paging.
Malformed page numbers use page one, and pages outside the existing 100-page
search window are rejected before any API call. Pages past the actual last page
return 404. An empty first page remains a valid landing page.

Pagination applies to the full ranked result, not to each employer or level
separately. Ordering is seniority, tech before sales/marketing within seniority,
then posting date. The scoped search total gives the page count. Count probes skip
whole preceding level/category buckets without downloading their rows; an offset
query starts inside the bucket containing the requested global page. Each API
request returns at most twelve rows. Adjacent pages therefore retain the same
ranking without repeating earlier rows or silently skipping junior openings.

Employer identity, country eligibility, open state, seniority and category are
rechecked on every returned row. Unavailable search never falls back to broad
jobs. No database, backend, dependency or search-setting change is required.
