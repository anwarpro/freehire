import { expect, it, vi } from 'vitest';
import { createApi } from './api.js';

it('uses public curriculum endpoints and preserves the filtered list total', async () => {
  const fetcher = vi.fn<typeof fetch>()
    .mockResolvedValueOnce(new Response(JSON.stringify({ data: { tracks: [{ id: 'l1', label: 'L1', count: 4 }], updating: true } })))
    .mockResolvedValueOnce(new Response(JSON.stringify({ data: [], meta: { total: 4, limit: 20, offset: 20 } })));
  const client = createApi(fetcher);
  expect((await client.publicCurriculum()).tracks[0]?.count).toBe(4);
  expect(await client.publicCurriculumJobs('l1', 20, 20)).toMatchObject({ items: [], total: 4 });
  expect(String(fetcher.mock.calls[0]?.[0])).toBe('/api/v1/curriculum/tracks');
  expect(String(fetcher.mock.calls[1]?.[0])).toBe('/api/v1/curriculum/tracks/l1/jobs?limit=20&offset=20');
});
