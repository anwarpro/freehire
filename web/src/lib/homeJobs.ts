import type { Slice } from './api';
import { collectionBySlug } from './collections';
import { SENIORITY_VALUES } from './generated/contracts';
import { HOME_TECH_CATEGORIES, HOME_COMMERCIAL_CATEGORIES } from './homeJobScope';
import type { Job } from './types';

const collection = collectionBySlug('bangladeshi-employers');
if (!collection?.params.company_slug) throw new Error('Missing reviewed homepage employers');
const employers = new Set(collection.params.company_slug.split(','));
export const HOME_JOBS_QUERY = new URLSearchParams({ ...collection.params, sort: 'posted_at' }).toString();
const LIMIT = 12;

type SearchJobs = (params: URLSearchParams, limit: number, offset: number) => Promise<Slice<Job>>;

/** Query each level before limiting the homepage, so a junior vacancy cannot be
 *  crowded out by twelve newer senior roles. Existing search handles public/open
 *  visibility and duplicate suppression. Unspecified seniority is last.
 *  Within each level, tech/IT precedes sales/marketing. The curated collection
 *  pins employer identity, not remote eligibility. */
export async function loadHomeJobs(searchJobs: SearchJobs): Promise<Job[]> {
  const jobs: Job[] = [];
  const seen = new Set<string>();
  for (const level of [...SENIORITY_VALUES, '']) {
    for (const categories of [HOME_TECH_CATEGORIES, HOME_COMMERCIAL_CATEGORIES]) {
      const params = new URLSearchParams(HOME_JOBS_QUERY);
      params.set('category', categories.join(','));
      if (level) params.set('seniority', level);
      else params.set('seniority_exclude', SENIORITY_VALUES.join(','));
      const result = await searchJobs(params, LIMIT - jobs.length, 0);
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
        if (jobs.length === LIMIT) return jobs;
      }
    }
  }
  return jobs;
}
