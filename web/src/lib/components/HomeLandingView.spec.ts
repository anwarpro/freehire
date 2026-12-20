import { render, screen, within } from '@testing-library/svelte';
import { describe, expect, it, vi } from 'vitest';
import HomeLandingView from './HomeLandingView.svelte';
import type { FacetCounts } from '#lib/types.js';

vi.mock('./filters/FilterModal.svelte', () => ({ default: () => {} }));
vi.mock('./HeaderSearch.svelte', () => ({ default: () => {} }));
vi.mock('./JobRow.svelte', () => ({ default: () => {} }));

vi.mock('$app/paths', () => ({ resolve: (p: string) => p, base: '', assets: '' }));
vi.mock('$app/navigation', () => ({ goto: vi.fn(), afterNavigate: vi.fn(), beforeNavigate: vi.fn() }));

function counts(seniority: Record<string, number>): FacetCounts {
  return { total: 2000, facets: { seniority, category: { backend: 100 } }, stats: {} };
}

describe('homepage experience summary', () => {
  it('names the developer-role restriction when its result is empty', () => {
    render(HomeLandingView, { counts: null, scale: null, recentJobs: [], recentJobsTotal: 0 });
    expect(screen.getByText('No matching developer jobs from reviewed Bangladeshi companies are available right now. Check back soon.')).toBeTruthy();
  });

  it('shows all three totals and links to the matching filters', () => {
    render(HomeLandingView, { counts: counts({ junior: 1234, middle: 50, senior: 9, lead: 400 }), scale: null });
    const summary = screen.getByRole('navigation', { name: 'Browse by experience level' });
    for (const [label, value, total] of [
      ['Junior level', 'junior', '1,234'], ['Mid level', 'middle', '50'], ['Senior level', 'senior', '9'],
    ] as const) {
      const card = within(summary).getByRole('link', { name: new RegExp(label) });
      expect(card.getAttribute('href')).toBe(`/jobs?seniority=${value}&sort=developer`);
      expect(within(card).getByText(total)).toBeTruthy();
    }
    const feed = screen.getByRole('region', { name: 'Jobs at Bangladeshi companies' });
    const destination = new URL(within(feed).getByRole('link', { name: 'View all jobs' }).getAttribute('href') ?? '', 'https://example.test');
    expect(destination.searchParams.get('sort')).toBe('developer');
    expect(destination.searchParams.get('developer_roles_only')).toBe('true');
    expect(destination.searchParams.get('order')).toBe('desc');
    expect(destination.searchParams.get('countries')).toBe('bd');
    expect(destination.searchParams.get('company_slug')).toBeTruthy();
    expect(within(feed).getByText('Frontend, backend and related developer jobs from Bangladeshi companies. Intern and junior roles first, newest within each level.')).toBeTruthy();
  });

  it('shows measured zeroes for levels absent from a successful distribution', () => {
    render(HomeLandingView, { counts: counts({ junior: 2 }), scale: null });
    const summary = screen.getByRole('navigation', { name: 'Browse by experience level' });
    expect(within(summary).getAllByText('0')).toHaveLength(2);
  });

  it.each([null, { total: 0, facets: {}, stats: {} }])('keeps level links without inventing counts when unavailable (%s)', (unavailable) => {
    render(HomeLandingView, { counts: unavailable, scale: null });
    const summary = screen.getByRole('navigation', { name: 'Browse by experience level' });
    expect(within(summary).getAllByRole('link')).toHaveLength(3);
    expect(within(summary).getAllByText('Count temporarily unavailable')).toHaveLength(3);
    expect(within(summary).queryByText('0')).toBeNull();
  });
});
