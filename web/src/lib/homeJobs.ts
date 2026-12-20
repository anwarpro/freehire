import type { Slice } from './api';
import { collectionBySlug } from './collections';
import { MAX_PAGE, pageOffset } from './pagination';
import type { Job } from './types';

const collection = collectionBySlug('bangladeshi-employers');
if (!collection?.params.company_slug) throw new Error('Missing reviewed homepage employers');
const employers = new Set(collection.params.company_slug.split(','));
const params = new URLSearchParams({ ...collection.params, developer_roles_only: 'true', sort: 'developer', order: 'desc' });
// The indexed development-role evidence is authoritative even when a source's
// category is missing. A second category intersection would lose valid roles.
params.delete('category');
export const HOME_JOBS_QUERY = params.toString();
export const HOME_JOB_PAGE_SIZE = 12;

type SearchJobs = (params: URLSearchParams, limit: number, offset: number) => Promise<Slice<Job>>;

/** The API orders the full scoped result junior first, newest within each level, using
 * the same query as View all. Keep the reviewed homepage scope even when a
 * backend temporarily fails to honor one of its filters. */
export async function loadHomeJobs(searchJobs: SearchJobs, pageNumber = 1): Promise<{ items: Job[]; total: number }> {
  if (!Number.isInteger(pageNumber) || pageNumber < 1 || pageNumber > MAX_PAGE) throw new Error('Invalid homepage jobs page');
  const result = await searchJobs(new URLSearchParams(HOME_JOBS_QUERY), HOME_JOB_PAGE_SIZE, pageOffset(pageNumber, HOME_JOB_PAGE_SIZE));
  if (result.total === undefined || !Number.isFinite(result.total) || result.total < 0) throw new Error('Missing homepage jobs count');
  const total = Math.min(result.total, MAX_PAGE * HOME_JOB_PAGE_SIZE);
  const seen = new Set<string>();
  const items = result.items.filter(job => {
    if (!employers.has(job.company_slug) || !job.countries?.includes('bd')
      || job.closed_at
      || seen.has(job.public_slug)) return false;
    seen.add(job.public_slug);
    return true;
  });
  return { items, total };
}
