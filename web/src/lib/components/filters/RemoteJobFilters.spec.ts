import { fireEvent, render, screen } from '@testing-library/svelte';
import { expect, it, vi } from 'vitest';
import { emptyFilters, filtersFromParams } from '#lib/facetModel.js';
import RemoteJobFilters from './RemoteJobFilters.svelte';

it('applies, switches and clears the remote eligibility shortcuts', async () => {
  const onApply = vi.fn();
  const view = render(RemoteJobFilters, { filters: emptyFilters(), onApply });
  await fireEvent.click(screen.getByRole('button', { name: 'Work From Anywhere (WFA)' }));
  let params = new URLSearchParams(onApply.mock.lastCall?.[0]);
  expect(params.get('regions')).toBe('global');
  await view.rerender({ filters: filtersFromParams(params), onApply });
  expect(screen.getByRole('button', { name: 'Work From Anywhere (WFA)' }).getAttribute('aria-pressed')).toBe('true');
  await fireEvent.click(screen.getByRole('button', { name: 'Regional Remote' }));
  params = new URLSearchParams(onApply.mock.lastCall?.[0]);
  expect(params.get('regions_exclude')).toBe('global,none');
  await view.rerender({ filters: filtersFromParams(params), onApply });
  await fireEvent.click(screen.getByRole('button', { name: 'Regional Remote' }));
  expect(new URLSearchParams(onApply.mock.lastCall?.[0]).has('work_mode')).toBe(false);
});
