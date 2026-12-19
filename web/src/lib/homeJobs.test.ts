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
  return vi.fn(async (params: URLSearchParams, limit: number) => ({
    items: (groups[params.get('seniority') ?? ''] ?? [])
      .filter(j => params.get('category')?.split(',').includes(j.enrichment?.category ?? ''))
      .slice(0, limit),
    hasMore: false,
  }));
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
    expect((await loadHomeJobs(search)).map(j => j.public_slug)).toEqual([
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
    expect(result).toHaveLength(12);
    expect(result[0]?.public_slug).toBe('intern');
    expect(result.slice(1).every(j => j.enrichment?.seniority === 'junior')).toBe(true);
    expect(search).toHaveBeenCalledTimes(3);
    expect(search.mock.calls[2]?.[1]).toBe(11);
  });

  it('keeps the full level order and puts unclassified jobs last without guessing', async () => {
    const levels = ['intern', 'junior', 'middle', 'senior', 'lead', 'staff', 'principal', 'c_level', ''];
    const search = searchFor(Object.fromEntries(levels.map(level => [level, [job(level || 'unknown', level)]])));
    expect((await loadHomeJobs(search)).map(j => j.enrichment?.seniority)).toEqual(levels);
    expect(search.mock.calls.at(-1)?.[0].get('seniority_exclude')).toBe(levels.slice(0, -1).join(','));
  });

  it('fails closed if search ignores seniority or employer filters', async () => {
    const search = vi.fn(async () => ({ items: [job('foreign', 'senior', { company_slug: 'nbdr' })], hasMore: false }));
    expect(await loadHomeJobs(search)).toEqual([]);
  });

  it('prefers tech within a level while keeping sales/marketing and junior priority', async () => {
    const role = (slug: string, seniority: string, category: string) => job(slug, seniority, { enrichment: { seniority, category } });
    const search = searchFor({
      junior: [role('sales', 'junior', 'sales'), role('marketing', 'junior', 'marketing'), role('developer', 'junior', 'frontend')],
      senior: [role('senior-developer', 'senior', 'backend')],
    });
    expect((await loadHomeJobs(search)).map(j => j.public_slug)).toEqual(['developer', 'sales', 'marketing', 'senior-developer']);
  });

  it('rejects unrelated and unclassified roles even when a category filter is ignored', async () => {
    const categories = ['hr', 'finance', 'logistics', 'operations', 'other', ''];
    const search = vi.fn(async () => ({
      items: categories.map(category => job(category || 'unknown', 'junior', { enrichment: { seniority: 'junior', category } })),
      hasMore: false,
    }));
    expect(await loadHomeJobs(search)).toEqual([]);
  });

  it('never falls back to unreviewed companies for an empty collection', async () => {
    expect(await loadHomeJobs(searchFor({}))).toEqual([]);
  });

  it('propagates failure instead of replacing the section with worldwide jobs', async () => {
    await expect(loadHomeJobs(vi.fn().mockRejectedValue(new Error('offline')))).rejects.toThrow('offline');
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
