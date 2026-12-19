import { render, screen, within } from '@testing-library/svelte';
import { describe, expect, it, vi } from 'vitest';
import HomeLandingView from './HomeLandingView.svelte';
import type { FacetCounts } from '#lib/types.js';

vi.mock('./filters/FilterModal.svelte', () => ({ default: () => {} }));
vi.mock('./HeaderSearch.svelte', () => ({ default: () => {} }));
vi.mock('./JobRow.svelte', () => ({ default: () => {} }));

vi.mock('$app/paths', () => ({ resolve: (p: string, params?: { track: string }) => p.replace('[track]', params?.track ?? '[track]'), base: '', assets: '' }));
vi.mock('$app/navigation', () => ({ goto: vi.fn(), afterNavigate: vi.fn(), beforeNavigate: vi.fn() }));

function counts(seniority: Record<string, number>): FacetCounts {
  return { total: 2000, facets: { seniority, category: { backend: 100 } }, stats: {} };
}

describe('homepage experience summary', () => {
  it('shows all three totals before categories and links to the matching filters', () => {
    render(HomeLandingView, { counts: counts({ junior: 1234, middle: 50, senior: 9, lead: 400 }), scale: null });
    const summary = screen.getByRole('navigation', { name: 'Browse by experience level' });
    for (const [label, value, total] of [
      ['Junior level', 'junior', '1,234'], ['Mid level', 'middle', '50'], ['Senior level', 'senior', '9'],
    ] as const) {
      const card = within(summary).getByRole('link', { name: new RegExp(label) });
      expect(card.getAttribute('href')).toBe(`/jobs?seniority=${value}`);
      expect(within(card).getByText(total)).toBeTruthy();
    }
    const categories = screen.getByRole('heading', { name: 'Find your direction', level: 2 });
    expect(summary.compareDocumentPosition(categories) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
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

describe('homepage curriculum filters', () => {
  it('uses configured labels and counts and links zero-count tracks too', () => {
    render(HomeLandingView, { counts: null, scale: null, curriculum: {
      tracks: [{ id: 'l1', label: 'L1', count: 1234 }, { id: 'python', label: 'Python', count: 0 }], updating: true,
    } });
    const nav = screen.getByRole('navigation', { name: 'Browse by curriculum' });
    expect(within(nav).getByRole('link', { name: /L1/ }).getAttribute('href')).toBe('/curriculum/l1');
    expect(within(nav).getByText('1,234')).toBeTruthy();
    expect(within(nav).getByRole('link', { name: /Python/ }).getAttribute('href')).toBe('/curriculum/python');
    expect(within(nav).getByText('0')).toBeTruthy();
    expect(screen.getByText(/Counts show jobs processed so far/)).toBeTruthy();
  });
  it('shows unavailable instead of manufactured zeros', () => {
    render(HomeLandingView, { counts: null, scale: null });
    expect(screen.getByText('Curriculum counts temporarily unavailable.')).toBeTruthy();
    expect(screen.queryByRole('navigation', { name: 'Browse by curriculum' })).toBeNull();
  });
});
