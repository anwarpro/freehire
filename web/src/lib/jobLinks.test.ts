import { describe, expect, it, vi } from 'vitest';
import type { Job } from './types';
import { collectJobLinks } from './jobLinks';
const job = (slug: string) => ({ public_slug: slug }) as Job;
const options = () => ({
  params: new URLSearchParams('q=python&source=bdjobs&work_mode=remote&regions=global&page=3'),
  signal: new AbortController().signal,
  include: () => true,
  jobUrl: (slug: string) => `https://jobs.example/jobs/${slug}`,
});
describe('all filtered job links', () => {
  it('starts at zero, preserves filters, visits every page and deduplicates in order', async () => {
    const search = vi.fn()
      .mockResolvedValueOnce({ items: [job('one'), job('two')], total: 4, hasMore: true })
      .mockResolvedValueOnce({ items: [job('two'), job('three')], total: 4, hasMore: false });
    const opts = options();
    const links = await collectJobLinks({ ...opts, search, include: (j) => j.public_slug !== 'two' });
    expect(links).toEqual(['https://jobs.example/jobs/one', 'https://jobs.example/jobs/three']);
    expect(search.mock.calls.map((c) => c[2])).toEqual([0, 2]);
    for (const call of search.mock.calls) {
      expect(call[0].toString()).toBe('q=python&source=bdjobs&work_mode=remote&regions=global');
      expect(call[1]).toBe(100);
    }
    expect(opts.params.get('page')).toBe('3');
  });
  it('returns an empty list for no results', async () => {
    const search = vi.fn().mockResolvedValue({ items: [], total: 0, hasMore: false });
    expect(await collectJobLinks({ ...options(), search })).toEqual([]);
  });
  it('refuses overflow without returning a partial export', async () => {
    const search = vi.fn().mockResolvedValue({ items: [job('one')], total: 10001, hasMore: true });
    await expect(collectJobLinks({ ...options(), search })).rejects.toThrow('Narrow the filters');
    expect(search).toHaveBeenCalledOnce();
  });
  it('propagates later-page failures instead of returning the first page', async () => {
    const search = vi.fn()
      .mockResolvedValueOnce({ items: [job('one')], total: 2, hasMore: true })
      .mockRejectedValueOnce(new Error('Network unavailable'));
    await expect(collectJobLinks({ ...options(), search })).rejects.toThrow('Network unavailable');
  });
  it('does not loop on an empty intermediate page', async () => {
    const search = vi.fn().mockResolvedValue({ items: [], hasMore: true });
    await expect(collectJobLinks({ ...options(), search })).rejects.toThrow('results changed');
    expect(search).toHaveBeenCalledOnce();
  });
  it('cancels even when the underlying request ignores abort', async () => {
    const controller = new AbortController();
    const search = vi.fn().mockImplementation(async () => {
      controller.abort();
      return { items: [job('one')], hasMore: false };
    });
    await expect(collectJobLinks({ ...options(), signal: controller.signal, search })).rejects.toMatchObject({ name: 'AbortError' });
  });
});
