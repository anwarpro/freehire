import { describe, expect, it } from 'vitest';
import { emptyFilters, filtersFromParams, filtersToParams } from './facetModel';
import { remoteJobFilters, selectedRemoteJobScope } from './remoteJobs';

describe('remote job presets', () => {
  it('requires explicit worldwide remote eligibility and retains other filters', () => {
    const initial = filtersFromParams(new URLSearchParams('q=python&source=bdjobs&countries=bd&work_mode=office&regions=asia'));
    const filters = remoteJobFilters(initial, 'anywhere');
    const params = filtersToParams(filters);
    expect(params.get('work_mode')).toBe('remote');
    expect(params.get('regions')).toBe('global');
    expect(params.get('regions_exclude')).toBeNull();
    expect(params.get('q')).toBe('python');
    expect(params.get('source')).toBe('bdjobs');
    expect(params.get('countries')).toBe('bd');
    expect(selectedRemoteJobScope(filtersFromParams(params))).toBe('anywhere');
    expect(initial.facets.regions?.include).toEqual(['asia']);
  });

  it('regional remote excludes worldwide and unresolved geography', () => {
    const filters = remoteJobFilters(remoteJobFilters(emptyFilters(), 'anywhere'), 'regional');
    const params = filtersToParams(filters);
    expect(params.get('work_mode')).toBe('remote');
    expect(params.get('regions')).toBeNull();
    expect(params.get('regions_exclude')).toBe('global,none');
    expect(selectedRemoteJobScope(filtersFromParams(params))).toBe('regional');
  });

  it('clears the preset and does not label manually narrowed filters as a preset', () => {
    const filters = remoteJobFilters(emptyFilters(), 'regional');
    expect(selectedRemoteJobScope(remoteJobFilters(filters, null))).toBeNull();
    filters.facets.work_mode?.include.push('hybrid');
    expect(selectedRemoteJobScope(filters)).toBeNull();
    expect(selectedRemoteJobScope(filtersFromParams(new URLSearchParams('work_mode=remote')))).toBeNull();
  });
});
