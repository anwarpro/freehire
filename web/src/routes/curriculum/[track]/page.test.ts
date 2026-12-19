import { beforeEach, expect, it, vi } from 'vitest';
const { publicCurriculum, publicCurriculumJobs } = vi.hoisted(() => ({ publicCurriculum: vi.fn(), publicCurriculumJobs: vi.fn() }));
vi.mock('#lib/server/api.js', () => ({ serverApi: () => ({ publicCurriculum, publicCurriculumJobs }) }));
import { load } from './+page.server';
const visit = (track = 'l1', query = '') => (load as (event: unknown) => Promise<unknown>)({
  params: { track }, url: new URL(`https://jobs.example/curriculum/${track}${query}`), fetch: vi.fn(),
});
beforeEach(() => {
  vi.resetAllMocks();
  publicCurriculum.mockResolvedValue({ tracks: [{ id: 'l1', label: 'L1', count: 30 }], updating: false });
  publicCurriculumJobs.mockResolvedValue({ items: [{ public_slug: 'matched-job' }], total: 30 });
});
it('loads only the chosen curriculum and pages it', async () => {
  expect(await visit('l1', '?page=2')).toMatchObject({ pageNumber: 2, track: { id: 'l1' } });
  expect(publicCurriculumJobs).toHaveBeenCalledExactlyOnceWith('l1', 20, 20);
});
it('rejects unknown or disabled tracks before reading jobs', async () => {
  await expect(visit('hidden')).rejects.toMatchObject({ status: 404 });
  expect(publicCurriculumJobs).not.toHaveBeenCalled();
});
it('rejects deep pages before making API requests', async () => {
  await expect(visit('l1', '?page=101')).rejects.toMatchObject({ status: 404 });
  expect(publicCurriculum).not.toHaveBeenCalled();
});
it('keeps an empty first page but rejects pages past the last match', async () => {
  publicCurriculumJobs.mockResolvedValue({ items: [], total: 0 });
  expect(await visit()).toMatchObject({ jobs: { total: 0 }, pageNumber: 1 });
  await expect(visit('l1', '?page=2')).rejects.toMatchObject({ status: 404 });
});
it('does not mask a service failure as an empty result', async () => {
  publicCurriculumJobs.mockRejectedValue(new Error('offline'));
  await expect(visit()).rejects.toThrow('offline');
});
