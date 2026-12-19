import { error, redirect } from '@sveltejs/kit';
import { serverApi } from '#lib/server/api.js';
import { HOME_JOB_PAGE_SIZE, loadHomeJobs } from '#lib/homeJobs.js';
import { parsePage, pageWithinWindow, pageExists } from '#lib/pagination.js';
import { isLegacyFeedUrl } from '#lib/legacyFeedUrl.js';
import type { PageServerLoad } from './$types';

// The homepage is the landing page: one search box, and under it the shortcuts into
// the catalogue that are worth naming out loud. The feed moved to /jobs.
//
// The page renders even if a call fails — `allSettled`, not `all`. Its job is to put
// the search box on screen, and a stats endpoint being cold or down must cost it its
// counters or recent jobs, never the box. Calls are public and bounded.
export const load: PageServerLoad = async ({ url, fetch }) => {
  // 301, query string carried through verbatim, so /?q=go&work_mode=remote still lands
  // on the same filtered feed.
  if (isLegacyFeedUrl(url.searchParams)) redirect(301, `/jobs${url.search}`);

  const jobsPage = parsePage(new URLSearchParams({ page: url.searchParams.get('jobs_page') ?? '' }));
  if (!pageWithinWindow(jobsPage)) error(404, 'Page not found');
  const api = serverApi(fetch);
  // Reuse unfiltered category/country counts for the search controls and the
  // seniority distribution for experience-level shortcuts.
  const [counts, scale, recentJobs] = await Promise.allSettled([
    api.facetCounts(new URLSearchParams(), { facets: ['category', 'countries', 'seniority'] }),
    api.catalogScale(),
    loadHomeJobs(api.searchJobs, jobsPage),
  ]);

  const jobPage = recentJobs.status === 'fulfilled' ? recentJobs.value : null;
  if (jobPage && !pageExists(jobsPage, jobPage.total, HOME_JOB_PAGE_SIZE)) error(404, 'Page not found');
  return {
    jobsPage,
    recentJobsTotal: jobPage?.total ?? 0,
    counts: counts.status === 'fulfilled' ? counts.value : null,
    scale: scale.status === 'fulfilled' ? scale.value : null,
    recentJobs: jobPage?.items ?? null,
  };
};
