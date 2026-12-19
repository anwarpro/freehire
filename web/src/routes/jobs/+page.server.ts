import { error, redirect } from '@sveltejs/kit';
import { serverApi } from '#lib/server/api.js';
import { pageExists, pageOffset, pageWithinWindow, parsePage } from '#lib/pagination.js';
import type { PageServerLoad } from './$types';

const LIMIT = 20;

// /jobs IS the job feed. Server-render the first page of search results for the
// current URL filters, so the job rows are in the initial HTML. The URL query
// already carries the search params (q, facets, sort) in the shape the search API
// reads; `searchJobs` adds pagination. Filters/sort/"load more" then run
// client-side over the same client.
//
// The feed used to live at `/`, which is now the landing page. Every filter and
// pagination URL shared while it did still resolves — the homepage loader 301s them
// here — so this route inherits an audience that has been linking to it under the
// other path for a year.
export const load: PageServerLoad = async ({ url, fetch }) => {
  // An ordinary entry into the feed starts with Bangladesh for every visitor.
  // Put the default in the URL before searching, so SSR, hydration, pagination
  // and the filter controls all use the same country from the first render.
  // Explicit query links (including a deliberate worldwide search) keep their
  // own scope. A temporary redirect lets a future default change take effect.
  if (url.search === '') redirect(307, '/jobs?countries=bd');

  const params = new URLSearchParams(url.searchParams);
  if (!params.has('sort')) params.set('sort', 'developer');
  // `page` addresses the feed rather than filtering it; the API would ignore it,
  // and leaving it in would make it part of what the client seeds its filters from.
  params.delete('page');

  // Serve the page the URL asks for, so the <a href> pagination under the feed
  // leads somewhere: each of those links has to render its own rows.
  const pageNumber = parsePage(url.searchParams);
  // Before the search, not after: a page past the window is the most expensive one
  // the URL could name, and refusing it afterwards would mean paying for it first.
  if (!pageWithinWindow(pageNumber)) error(404, 'Page not found');
  const initial = await serverApi(fetch).searchJobs(params, LIMIT, pageOffset(pageNumber));
  // See the collections loader: a page past the last one the matches fill is an
  // empty, self-canonical 200 — a soft 404 dressed as a listing. Page 1 always
  // stands, so a filter combination nothing matches still renders the feed's own
  // empty state rather than the site's 404.
  if (!pageExists(pageNumber, initial.total)) error(404, 'Page not found');
  return { initial, filterParams: params.toString(), pageNumber };
};
