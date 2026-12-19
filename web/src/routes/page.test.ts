import { beforeEach, describe, expect, it, vi } from 'vitest';

const { searchJobs, facetCounts, catalogScale, publicCurriculum } = vi.hoisted(() => ({
  searchJobs: vi.fn(), facetCounts: vi.fn(), catalogScale: vi.fn(), publicCurriculum: vi.fn(),
}));
vi.mock('#lib/server/api.js', () => ({
  serverApi: () => ({ searchJobs, facetCounts, catalogScale, publicCurriculum }),
}));
import { load } from './+page.server';
import { HOME_TECH_CATEGORIES } from '#lib/homeJobScope.js';
import { HOME_JOBS_QUERY } from '#lib/homeJobs.js';

function visit(path = '/') {
  return (load as (event: unknown) => Promise<unknown>)({
    url: new URL(path, 'https://jobs.example'), fetch: vi.fn(),
  });
}

describe('homepage recent Bangladesh jobs', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    publicCurriculum.mockResolvedValue(null);
    facetCounts.mockResolvedValue({ total: 3 });
    catalogScale.mockResolvedValue({ companies: 2 });
    searchJobs.mockResolvedValue({ items: [{ public_slug: 'latest-role', company_slug: 'ati', countries: ['bd'], collections: ['bangladeshi-employers'], enrichment: { seniority: 'intern', category: 'backend' } }], total: 40 });
  });

  it('loads employer-scoped junior-first jobs for the initial HTML', async () => {
    expect(await visit()).toMatchObject({ recentJobs: [{ public_slug: 'latest-role' }] });
    const expected = new URLSearchParams(HOME_JOBS_QUERY);
    expected.set('seniority', 'intern');
    expected.set('category', HOME_TECH_CATEGORIES.join(','));
    expect(searchJobs).toHaveBeenCalledWith(expected, 12, 0);
  });

  it('loads experience totals with the existing unfiltered category counts', async () => {
    const counts = { total: 20, facets: { seniority: { junior: 4, middle: 7, senior: 9 } }, stats: {} };
    facetCounts.mockResolvedValue(counts);
    expect(await visit()).toMatchObject({ counts });
    expect(facetCounts).toHaveBeenCalledExactlyOnceWith(
      new URLSearchParams(), { facets: ['category', 'countries', 'seniority'] },
    );
  });

  it('preserves search, counts and scale when recent jobs fail', async () => {
    searchJobs.mockRejectedValue(new Error('Search unavailable'));
    expect(await visit()).toEqual({
      curriculum: null, counts: { total: 3 }, scale: { companies: 2 }, recentJobs: null, jobsPage: 1, recentJobsTotal: 0,
    });
  });

  it('distinguishes an empty result from a failed search', async () => {
    searchJobs.mockResolvedValue({ items: [], total: 0 });
    expect(await visit()).toMatchObject({ recentJobs: [] });
  });

  it('keeps recent jobs available when aggregate endpoints fail', async () => {
    facetCounts.mockRejectedValue(new Error('Unavailable'));
    catalogScale.mockRejectedValue(new Error('Unavailable'));
    expect(await visit()).toMatchObject({
      counts: null, scale: null, recentJobs: [{ public_slug: 'latest-role' }],
    });
  });

  it('keeps homepage job pages on home and passes the global offset', async () => {
    expect(await visit('/?jobs_page=2')).toMatchObject({ jobsPage: 2, recentJobsTotal: 40 });
    const expected = new URLSearchParams(HOME_JOBS_QUERY);
    expected.set('category', HOME_TECH_CATEGORIES.join(','));
    expected.set('seniority', 'intern');
    expect(searchJobs).toHaveBeenCalledWith(expected, 12, 12);
  });

  it('returns 404 for pages outside the window before making API calls', async () => {
    await expect(visit('/?jobs_page=101')).rejects.toMatchObject({ status: 404 });
    expect(searchJobs).not.toHaveBeenCalled();
  });

  it('returns 404 for pages past the actual result count', async () => {
    searchJobs.mockResolvedValue({ items: [], total: 0 });
    await expect(visit('/?jobs_page=2')).rejects.toMatchObject({ status: 404 });
  });

  it('preserves legacy filtered links without making homepage requests', async () => {
    await expect(visit('/?countries=bd')).rejects.toMatchObject({
      status: 301, location: '/jobs?countries=bd',
    });
    expect(searchJobs).not.toHaveBeenCalled();
  });
});

it('loads configured curriculum cards and tolerates their endpoint being unavailable', async () => {
  const curriculum = { tracks: [{ id: 'l1', label: 'L1', count: 7 }], updating: true };
  publicCurriculum.mockResolvedValue(curriculum);
  expect(await visit()).toMatchObject({ curriculum });
  publicCurriculum.mockRejectedValue(new Error('offline'));
  expect(await visit()).toMatchObject({ curriculum: null });
});
