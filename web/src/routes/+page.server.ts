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
// chips, counters or recent jobs, never the box. Calls are public and bounded.
export const load: PageServerLoad = async ({ url, fetch }) => {
  // 301, query string carried through verbatim, so /?q=go&work_mode=remote still lands
  // on the same filtered feed.
  if (isLegacyFeedUrl(url.searchParams)) redirect(301, `/jobs${url.search}`);

  const jobsPage = parsePage(new URLSearchParams({ page: url.searchParams.get('jobs_page') ?? '' }));
  if (!pageWithinWindow(jobsPage)) error(404, 'Page not found');
  const api = serverApi(fetch);
  // Near enough the call the search box makes for itself on a listless page —
  // unfiltered, with `category` for the empty dropdown and `seniority` for the summary.
  // Asking here means the busiest page in the site serves its chips from the SSR it
  // already pays for, and hands the box the distribution instead of making it fetch
  // the same thing again on first focus. `countries` rides along for the second row of
  // chips: a job hunt is a place as often as it is a craft.
  const [counts, scale, recentJobs, curriculum] = await Promise.allSettled([
    api.facetCounts(new URLSearchParams(), { facets: ['category', 'countries', 'seniority'] }),
    api.catalogScale(),
    loadHomeJobs(api.searchJobs, jobsPage),
    api.publicCurriculum(),
  ]);

  const jobPage = recentJobs.status === 'fulfilled' ? recentJobs.value : null;
  if (jobPage && !pageExists(jobsPage, jobPage.total, HOME_JOB_PAGE_SIZE)) error(404, 'Page not found');
  return {
    curriculum: curriculum.status === 'fulfilled' ? curriculum.value : null,
    jobsPage,
    recentJobsTotal: jobPage?.total ?? 0,
    counts: counts.status === 'fulfilled' ? counts.value : null,
    scale: scale.status === 'fulfilled' ? scale.value : null,
    recentJobs: jobPage?.items ?? null,
  };
};
