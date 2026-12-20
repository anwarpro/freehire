import { describe, expect, it, vi } from 'vitest';
import { HOME_JOBS_QUERY, loadHomeJobs } from './homeJobs';
import { collectionBySlug } from './collections';
import type { Job } from './types';

function job(slug: string, extra: Partial<Job> = {}): Job {
  return { public_slug: slug, company_slug: 'ati', countries: ['bd'],
    enrichment: { category: 'backend', seniority: 'junior' }, ...extra } as Job;
}

describe('homepage newest-first feed', () => {
  it('uses the same server sort and scope for homepage and View all', async () => {
    const rows = [job('five-day-senior-backend', { posted_at: '2026-12-15T00:00:00Z', enrichment: { category: 'backend', seniority: 'senior' } }),
      job('six-month-junior-developer', { posted_at: '2026-06-20T00:00:00Z', enrichment: { category: 'frontend', seniority: 'junior' } })];
    const search = vi.fn().mockResolvedValue({ items: rows, total: 2 });
    expect(await loadHomeJobs(search)).toEqual({ items: rows, total: 2 });
    expect(search).toHaveBeenCalledExactlyOnceWith(new URLSearchParams(HOME_JOBS_QUERY), 12, 0);
    const params = new URLSearchParams(HOME_JOBS_QUERY);
    expect(params.get('sort')).toBe('developer');
    expect(params.get('developer_roles_only')).toBe('true');
    expect(params.get('order')).toBe('desc');
    const scope = collectionBySlug('bangladeshi-employers')?.params;
    expect(params.get('company_slug')).toBe(scope?.company_slug);
    expect(params.get('countries')).toBe('bd');
    expect(params.has('category')).toBe(false);
  });

  it('pages the globally sorted API result without downloading earlier pages', async () => {
    const rows = Array.from({ length: 27 }, (_, i) => job(`job-${i}`));
    const search = vi.fn(async (_params: URLSearchParams, limit: number, offset: number) => ({ items: rows.slice(offset, offset + limit), total: rows.length, hasMore: offset + limit < rows.length }));
    const pages = await Promise.all([1, 2, 3].map(page => loadHomeJobs(search, page)));
    expect(pages.map(p => p.items.length)).toEqual([12, 12, 3]);
    expect(pages.flatMap(p => p.items)).toEqual(rows);
    expect(search.mock.calls.map(([, , offset]) => offset)).toEqual([0, 12, 24]);
    expect(pages.every(p => p.total === 27)).toBe(true);
  });

  it('rejects foreign, closed, unreviewed-employer, repeated rows if filters drift', async () => {
    const search = vi.fn().mockResolvedValue({ items: [job('good'), job('good'),
      job('foreign', { countries: ['us'] }), job('closed', { closed_at: '2026-12-19T00:00:00Z' }),
      job('unreviewed', { company_slug: 'nbdr' })], total: 6 });
    expect((await loadHomeJobs(search)).items.map(j => j.public_slug)).toEqual(['good']);
  });

  it('keeps onsite, remote and hybrid eligible jobs', async () => {
    const rows = ['onsite', 'remote', 'hybrid'].map(work_mode => job(work_mode, { work_mode }));
    expect((await loadHomeJobs(vi.fn().mockResolvedValue({ items: rows, total: 3 }))).items).toEqual(rows);
  });

  it('does not widen an empty feed or hide a backend failure', async () => {
    expect(await loadHomeJobs(vi.fn().mockResolvedValue({ items: [], total: 0 }))).toEqual({ items: [], total: 0 });
    await expect(loadHomeJobs(vi.fn().mockRejectedValue(new Error('offline')))).rejects.toThrow('offline');
  });

  it.each([undefined, NaN, -1])('refuses an invalid count: %s', async total => {
    await expect(loadHomeJobs(vi.fn().mockResolvedValue({ items: [], total }))).rejects.toThrow('Missing homepage jobs count');
  });

  it.each([0, 1.5, 101])('rejects invalid page %s before querying', async page => {
    const search = vi.fn();
    await expect(loadHomeJobs(search, page)).rejects.toThrow('Invalid homepage jobs page');
    expect(search).not.toHaveBeenCalled();
  });
});

// Category can lag ingestion while the server's mandatory role evidence is
// already positive. Do not drop rows after pagination and misreport totals.
it('keeps server-qualified development rows with a missing category', async () => {
  const row=job('mern-developer', {enrichment:{seniority:'junior'}});
  const search=vi.fn().mockResolvedValue({items:[row],total:1});
  expect(await loadHomeJobs(search)).toEqual({items:[row],total:1});
  expect(new URLSearchParams(HOME_JOBS_QUERY).get('developer_roles_only')).toBe('true');
});
