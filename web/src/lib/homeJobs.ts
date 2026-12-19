import type { Slice } from './api';
import { collectionBySlug } from './collections';
import { SENIORITY_VALUES } from './generated/contracts';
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
 *  The curated collection pins employer identity, not remote eligibility. */
export async function loadHomeJobs(searchJobs: SearchJobs): Promise<Job[]> {
  const jobs: Job[] = [];
  const seen = new Set<string>();
  for (const level of [...SENIORITY_VALUES, '']) {
    const params = new URLSearchParams(HOME_JOBS_QUERY);
    if (level) params.set('seniority', level);
    else params.set('seniority_exclude', SENIORITY_VALUES.join(','));
    const result = await searchJobs(params, LIMIT - jobs.length, 0);
    for (const job of result.items) {
      // Fail closed even if search temporarily ignores an unavailable filter.
      // Missing employer evidence or a missing country never widens this section.
      if (!employers.has(job.company_slug)
        || !job.countries?.includes('bd')
        || job.closed_at
        || (job.enrichment?.seniority ?? '') !== level
        || seen.has(job.public_slug)) continue;
      jobs.push(job);
      seen.add(job.public_slug);
      if (jobs.length === LIMIT) return jobs;
    }
  }
  return jobs;
}
