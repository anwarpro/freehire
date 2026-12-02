import { emptyFacet, type JobFilters } from './facetModel';
import { REGION_UNSPECIFIED } from './facets';

export type RemoteJobScope = 'anywhere' | 'regional';

/** Compose existing indexed facets so URLs, saved searches and alerts agree.
 * Unknown eligibility is neither worldwide nor regional. */
export function remoteJobFilters(filters: JobFilters, scope: RemoteJobScope | null): JobFilters {
  return {
    ...filters,
    facets: {
      ...filters.facets,
      work_mode: { ...emptyFacet(), include: scope ? ['remote'] : [] },
      regions: {
        ...emptyFacet(),
        include: scope === 'anywhere' ? ['global'] : [],
        exclude: scope === 'regional' ? ['global', REGION_UNSPECIFIED] : [],
      },
    },
  };
}

export function selectedRemoteJobScope(filters: JobFilters): RemoteJobScope | null {
  const mode = filters.facets.work_mode;
  const regions = filters.facets.regions;
  if (!mode || mode.include.length !== 1 || mode.include[0] !== 'remote'
    || mode.exclude.length || mode.matchAll || !regions || regions.matchAll) return null;
  if (regions.include.length === 1 && regions.include[0] === 'global' && !regions.exclude.length) return 'anywhere';
  if (!regions.include.length && regions.exclude.length === 2
    && regions.exclude.includes('global') && regions.exclude.includes(REGION_UNSPECIFIED)) return 'regional';
  return null;
}
