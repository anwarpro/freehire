import { describe, expect, it, vi } from 'vitest';
import { HOME_JOBS_QUERY, loadHomeJobs } from './homeJobs';
import type { Job } from './types';
import { collectionBySlug } from './collections';
import { HOME_TECH_CATEGORIES, HOME_COMMERCIAL_CATEGORIES } from './homeJobScope';

function job(slug: string, seniority = 'junior', extra: Partial<Job> = {}): Job {
  return {
    public_slug: slug, company_slug: 'ati', title: slug, countries: ['bd'],
    enrichment: { seniority, category: 'backend' },
    posted_at: '2026-12-18T00:00:00Z', ...extra,
  } as Job;
}

function searchFor(groups: Record<string, Job[]>) {
  return vi.fn(async (params: URLSearchParams, limit: number, offset = 0) => {
    const source = params.has('seniority') ? groups[params.get('seniority') ?? ''] ?? []
      : params.has('seniority_exclude') ? groups[''] ?? [] : Object.values(groups).flat();
    const items = source.filter(j => params.get('category')?.split(',').includes(j.enrichment?.category ?? ''));
    return { items: items.slice(offset, offset + limit), total: items.length, hasMore: offset + limit < items.length };
  });
}

describe('homepage Bangladeshi employer jobs', () => {
  it('requires reviewed employer membership in addition to Bangladesh eligibility', async () => {
    const search = searchFor({ junior: [
      job('foreign-remote', 'junior', { company_slug: 'nbdr', collections: [] }),
      job('unknown-employer', 'junior', { company_slug: '' }),
      job('local-overseas', 'junior', { countries: ['us'] }),
      job('closed', 'junior', { closed_at: '2026-12-19T00:00:00Z' }),
      job('local-onsite', 'junior', { work_mode: 'onsite' }),
      job('local-remote', 'junior', { work_mode: 'remote' }),
      job('local-hybrid', 'junior', { work_mode: 'hybrid' }),
    ] });
    expect((await loadHomeJobs(search)).items.map(j => j.public_slug)).toEqual([
      'local-onsite', 'local-remote', 'local-hybrid',
    ]);
    for (const [params, limit] of search.mock.calls) {
      expect(params.get('countries')).toBe('bd');
      expect(params.get('company_slug')?.split(',')).toContain('ati');
      expect(params.has('collections')).toBe(false);
      expect(params.get('sort')).toBe('posted_at');
      expect(limit).toBeLessThanOrEqual(12);
    }
  });

  it('selects levels before applying the twelve-job limit and stops when full', async () => {
    const search = searchFor({
      intern: [job('intern', 'intern')],
      junior: Array.from({ length: 20 }, (_, i) => job(`junior-${i}`)),
      senior: [job('newer-senior', 'senior', { posted_at: '2026-12-19T00:00:00Z' })],
    });
    const result = await loadHomeJobs(search);
    expect(result.items).toHaveLength(12);
    expect(result.items[0]?.public_slug).toBe('intern');
    expect(result.items.slice(1).every(j => j.enrichment?.seniority === 'junior')).toBe(true);
    expect(search).toHaveBeenCalledTimes(4);
    expect(search.mock.calls[3]?.[1]).toBe(11);
  });

  it('keeps the full level order and puts unclassified jobs last without guessing', async () => {
    const levels = ['intern', 'junior', 'middle', 'senior', 'lead', 'staff', 'principal', 'c_level', ''];
    const search = searchFor(Object.fromEntries(levels.map(level => [level, [job(level || 'unknown', level)]])));
    expect((await loadHomeJobs(search)).items.map(j => j.enrichment?.seniority)).toEqual(levels);
    expect(search.mock.calls.at(-1)?.[0].get('seniority_exclude')).toBe(levels.slice(0, -1).join(','));
  });

  it('fails closed if search ignores seniority or employer filters', async () => {
    const search = vi.fn(async () => ({ items: [job('foreign', 'senior', { company_slug: 'nbdr' })], total: 1, hasMore: false }));
    expect((await loadHomeJobs(search)).items).toEqual([]);
  });

  it('prefers tech within a level while keeping sales/marketing and junior priority', async () => {
    const role = (slug: string, seniority: string, category: string) => job(slug, seniority, { enrichment: { seniority, category } });
    const search = searchFor({
      junior: [role('sales', 'junior', 'sales'), role('marketing', 'junior', 'marketing'), role('developer', 'junior', 'frontend')],
      senior: [role('senior-developer', 'senior', 'backend')],
    });
    expect((await loadHomeJobs(search)).items.map(j => j.public_slug)).toEqual(['developer', 'sales', 'marketing', 'senior-developer']);
  });

  it('rejects unrelated and unclassified roles even when a category filter is ignored', async () => {
    const categories = ['hr', 'finance', 'logistics', 'operations', 'other', ''];
    const search = vi.fn(async () => ({
      items: categories.map(category => job(category || 'unknown', 'junior', { enrichment: { seniority: 'junior', category } })),
      total: categories.length, hasMore: false,
    }));
    expect((await loadHomeJobs(search)).items).toEqual([]);
  });

  it('never falls back to unreviewed companies for an empty collection', async () => {
    expect((await loadHomeJobs(searchFor({}))).items).toEqual([]);
  });

  it('propagates failure instead of replacing the section with worldwide jobs', async () => {
    await expect(loadHomeJobs(vi.fn().mockRejectedValue(new Error('offline')))).rejects.toThrow('offline');
  });


  it('pages across level/category boundaries without repeating or skipping jobs', async () => {
    const make = (prefix: string, n: number, level: string, category = 'backend') => Array.from({ length: n }, (_, i) => job(`${prefix}-${i}`, level, { enrichment: { seniority: level, category } }));
    const groups = { intern: make('i', 5, 'intern'), junior: [...make('j', 10, 'junior'), ...make('s', 4, 'junior', 'sales')], middle: make('m', 8, 'middle') };
    const search = searchFor(groups);
    const pages = await Promise.all([1, 2, 3].map(n => loadHomeJobs(search, n)));
    expect(pages.map(p => p.items.length)).toEqual([12, 12, 3]);
    expect(pages.every(p => p.total === 27)).toBe(true);
    expect(pages.flatMap(p => p.items.map(j => j.public_slug))).toEqual(Object.values(groups).flat().map(j => j.public_slug));
    expect(search.mock.calls.every(([, limit]) => limit <= 12)).toBe(true);
  });

  it('uses offset/count probes instead of downloading the earlier pages', async () => {
    const search = searchFor({ intern: Array.from({ length: 40 }, (_, i) => job(`i-${i}`, 'intern')) });
    const result = await loadHomeJobs(search, 3);
    expect(result.items[0]?.public_slug).toBe('i-24');
    expect(result.items).toHaveLength(12);
    expect(search.mock.calls.some(([, limit, offset]) => limit === 12 && offset === 24)).toBe(true);
    expect(search.mock.calls.every(([, limit]) => limit <= 12)).toBe(true);
  });

  it('returns the count but no rows beyond the last real page', async () => {
    const search = searchFor({ junior: [job('only')] });
    expect(await loadHomeJobs(search, 2)).toEqual({ items: [], total: 1 });
    expect(search).toHaveBeenCalledTimes(1);
  });

  it('refuses pages beyond the existing search window before searching', async () => {
    const search = searchFor({});
    await expect(loadHomeJobs(search, 101)).rejects.toThrow('Invalid homepage jobs page');
    expect(search).not.toHaveBeenCalled();
  });

  it('uses the same employer and country scope for View all jobs', () => {
    const params = new URLSearchParams(HOME_JOBS_QUERY);
    expect(params.get('countries')).toBe('bd');
    expect(params.get('company_slug')?.split(',')).toEqual(expect.arrayContaining(['aci', 'ati', 'bdjobs-com', 'brac', 'brain-station-23', 'fronture-technologies', 'riseup-labs', 'ollyo', 'appifylab', 'authlab']));
    expect(params.get('sort')).toBe('posted_at');
    const scope = collectionBySlug('bangladeshi-employers')?.params;
    expect(scope?.company_slug).toBe(params.get('company_slug'));
    expect(scope?.countries).toBe('bd');
    expect(params.get('category')?.split(',')).toEqual([...HOME_TECH_CATEGORIES, ...HOME_COMMERCIAL_CATEGORIES]);
    expect(scope?.category).toBe(params.get('category'));
  });
});
