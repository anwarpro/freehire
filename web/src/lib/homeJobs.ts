import type { Slice } from './api';
import { collectionBySlug } from './collections';
import { SENIORITY_VALUES } from './generated/contracts';
import { HOME_TECH_CATEGORIES, HOME_COMMERCIAL_CATEGORIES } from './homeJobScope';
import { MAX_PAGE, pageOffset } from './pagination';
import type { Job } from './types';

const collection = collectionBySlug('bangladeshi-employers');
if (!collection?.params.company_slug) throw new Error('Missing reviewed homepage employers');
const employers = new Set(collection.params.company_slug.split(','));
export const HOME_JOBS_QUERY = new URLSearchParams({ ...collection.params, sort: 'posted_at' }).toString();
export const HOME_JOB_PAGE_SIZE = 12;

type SearchJobs = (params: URLSearchParams, limit: number, offset: number) => Promise<Slice<Job>>;

/** Query each level before limiting the homepage, so a junior vacancy cannot be
 *  crowded out by twelve newer senior roles. Existing search handles public/open
 *  visibility and duplicate suppression. Unspecified seniority is last.
 *  Bucket counts skip whole earlier groups on later pages without downloading
 *  their rows. Every page preserves the same global ordering and search window.
 *  Within each level, tech/IT precedes sales/marketing. The curated collection
 *  pins employer identity, not remote eligibility. */
export async function loadHomeJobs(searchJobs: SearchJobs, pageNumber = 1): Promise<{ items: Job[]; total: number }> {
  if (!Number.isInteger(pageNumber) || pageNumber < 1 || pageNumber > MAX_PAGE) throw new Error('Invalid homepage jobs page');
  const summary = await searchJobs(new URLSearchParams(HOME_JOBS_QUERY), 1, 0);
  const total = Math.min(searchTotal(summary), MAX_PAGE * HOME_JOB_PAGE_SIZE);
  let skip = pageOffset(pageNumber, HOME_JOB_PAGE_SIZE);
  const jobs: Job[] = [];
  if (skip >= total) return { items: jobs, total };
  const seen = new Set<string>();
  for (const level of [...SENIORITY_VALUES, '']) {
    for (const categories of [HOME_TECH_CATEGORIES, HOME_COMMERCIAL_CATEGORIES]) {
      const params = new URLSearchParams(HOME_JOBS_QUERY);
      params.set('category', categories.join(','));
      if (level) params.set('seniority', level);
      else params.set('seniority_exclude', SENIORITY_VALUES.join(','));
      let result = await searchJobs(params, skip > 0 ? 1 : HOME_JOB_PAGE_SIZE - jobs.length, 0);
      if (skip > 0) {
        const bucketTotal = searchTotal(result);
        if (skip >= bucketTotal) {
          skip -= bucketTotal;
          continue;
        }
        result = await searchJobs(params, HOME_JOB_PAGE_SIZE - jobs.length, skip);
        skip = 0;
      }
      for (const job of result.items) {
        // Fail closed even if search temporarily ignores an unavailable filter.
        // Missing employer evidence, geography or category never widens the section.
        if (!employers.has(job.company_slug)
          || !job.countries?.includes('bd')
          || job.closed_at
          || (job.enrichment?.seniority ?? '') !== level
          || !(categories as readonly string[]).includes(job.enrichment?.category ?? '')
          || seen.has(job.public_slug)) continue;
        jobs.push(job);
        seen.add(job.public_slug);
        if (jobs.length === HOME_JOB_PAGE_SIZE) return { items: jobs, total };
      }
    }
  }
  return { items: jobs, total };
}

function searchTotal(result: Slice<Job>): number {
  if (result.total === undefined || !Number.isFinite(result.total) || result.total < 0) throw new Error('Missing homepage jobs count');
  return result.total;
}
