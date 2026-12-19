import { beforeEach, describe, expect, it, vi } from 'vitest';

const { searchJobs } = vi.hoisted(() => ({ searchJobs: vi.fn() }));
vi.mock('#lib/server/api.js', () => ({ serverApi: () => ({ searchJobs }) }));

import { load } from './+page.server';

function visit(path: string) {
  return (load as (event: unknown) => Promise<unknown>)({
    url: new URL(path, 'https://jobs.example'),
    fetch: vi.fn(),
  });
}

describe('/jobs opening country', () => {
  beforeEach(() => {
    searchJobs.mockReset();
    searchJobs.mockResolvedValue({ items: [], total: 60 });
  });

  it('redirects a bare entry before fetching worldwide jobs', async () => {
    await expect(visit('/jobs')).rejects.toMatchObject({
      status: 307,
      location: '/jobs?countries=bd',
    });
    expect(searchJobs).not.toHaveBeenCalled();
  });

  it('renders Bangladesh results and seeds the same visible filter', async () => {
    const result = await visit('/jobs?countries=bd');
    expect(searchJobs).toHaveBeenCalledWith(new URLSearchParams('countries=bd&sort=developer'), 20, 0);
    expect(result).toMatchObject({ filterParams: 'countries=bd&sort=developer', pageNumber: 1 });
  });

  it('keeps the country while paginating', async () => {
    const result = await visit('/jobs?countries=bd&page=2');
    expect(searchJobs).toHaveBeenCalledWith(new URLSearchParams('countries=bd&sort=developer'), 20, 20);
    expect(result).toMatchObject({ filterParams: 'countries=bd&sort=developer', pageNumber: 2 });
  });

  it.each(['countries=us', 'q=python', 'regions=global', 'countries=']) (
    'honors explicit query links: %s',
    async (query) => {
      await visit(`/jobs?${query}`);
      expect(searchJobs).toHaveBeenCalledWith(new URLSearchParams(`${query}&sort=developer`), 20, 0);
    },
  );

  it.each(['junior', 'middle', 'senior'])('retains %s experience and role order on page 2', async (level) => {
    await visit(`/jobs?seniority=${level}&sort=developer&page=2`);
    expect(searchJobs).toHaveBeenCalledWith(new URLSearchParams(`seniority=${level}&sort=developer`), 20, 20);
  });

  it.each(['posted_at', 'relevance', 'view_count', 'match'])('honors a manual sort: %s', async (sort) => {
    await visit(`/jobs?q=react&sort=${sort}`);
    expect(searchJobs).toHaveBeenCalledWith(new URLSearchParams(`q=react&sort=${sort}`), 20, 0);
  });
});
