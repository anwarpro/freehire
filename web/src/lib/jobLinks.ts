import type { Slice } from './api';
import type { Job } from './types';
import { API_WINDOW } from './pagination';

const BATCH_SIZE = 100;
type Search = (params: URLSearchParams, limit: number, offset: number, signal: AbortSignal) => Promise<Slice<Job>>;

/** Read the entire filtered search, never silently exporting a truncated page. */
export async function collectJobLinks(options: {
  params: URLSearchParams;
  search: Search;
  signal: AbortSignal;
  jobUrl: (slug: string) => string;
  include: (job: Job) => boolean;
  onProgress?: (count: number) => void;
}): Promise<string[]> {
  const { search, signal, jobUrl, include, onProgress } = options;
  const params = new URLSearchParams(options.params);
  params.delete('page');
  params.delete('limit');
  params.delete('offset');
  const jobs = new Map<string, Job>();
  let offset = 0;
  while (true) {
    signal.throwIfAborted();
    // oxlint-disable-next-line no-await-in-loop -- the next offset depends on this response; keep search load bounded
    const page = await search(new URLSearchParams(params), BATCH_SIZE, offset, signal);
    signal.throwIfAborted();
    if ((page.total ?? 0) > API_WINDOW) {
      throw new Error(`More than ${API_WINDOW.toLocaleString('en-US')} jobs match. Narrow the filters to copy all links.`);
    }
    for (const job of page.items) jobs.set(job.public_slug, job);
    onProgress?.(jobs.size);
    if (!page.hasMore) break;
    offset += page.items.length;
    if (!page.items.length) throw new Error('The results changed while collecting links. Please try again.');
    if (offset >= API_WINDOW) throw new Error('Too many matching jobs. Narrow the filters to copy all links.');
  }
  // Evaluate client-only filters after collection, so jobs hidden during the read
  // do not escape in the share text. Map insertion order retains search order.
  return [...jobs.values()].filter(include).map((job) => jobUrl(job.public_slug));
}
