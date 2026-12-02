import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import ShareJobLinks from './ShareJobLinks.svelte';
const { searchJobs, writeText, share } = vi.hoisted(() => ({ searchJobs: vi.fn(), writeText: vi.fn(), share: vi.fn() }));
vi.mock('#lib/api.js', () => ({ api: { searchJobs } }));
vi.mock('$app/paths', () => ({ resolve: (_path: string, params: { slug: string }) => `/jobs/${params.slug}` }));
const props = { params: 'source=bdjobs', origin: 'https://jobs.example', include: () => true };
beforeEach(() => {
  vi.resetAllMocks();
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });
  Object.defineProperty(navigator, 'share', { configurable: true, value: share });
  searchJobs.mockResolvedValue({ items: [{ public_slug: 'one' }, { public_slug: 'two' }], total: 2, hasMore: false });
  writeText.mockResolvedValue(undefined);
});
it('copies all links and offers an explicit native share action', async () => {
  render(ShareJobLinks, props);
  await fireEvent.click(screen.getByRole('button', { name: 'Copy & share all job links' }));
  await waitFor(() => expect(writeText).toHaveBeenCalledWith('https://jobs.example/jobs/one\nhttps://jobs.example/jobs/two'));
  expect((await screen.findByRole('textbox', { name: 'Filtered job links' })).getAttribute('readonly')).not.toBeNull();
  expect(share).not.toHaveBeenCalled();
  await fireEvent.click(screen.getByRole('button', { name: 'Share…' }));
  expect(share).toHaveBeenCalledWith({ title: 'Job opportunities', text: 'https://jobs.example/jobs/one\nhttps://jobs.example/jobs/two' });
});
it('retains selectable links and allows retry when clipboard permission is denied', async () => {
  writeText.mockRejectedValueOnce(new Error('Permission denied'));
  render(ShareJobLinks, props);
  await fireEvent.click(screen.getByRole('button', { name: 'Copy & share all job links' }));
  await screen.findByText('Clipboard access is unavailable. Select and copy the links below.');
  expect(screen.getByRole('textbox', { name: 'Filtered job links' })).toBeDefined();
  await fireEvent.click(screen.getByRole('button', { name: 'Copy all links' }));
  await screen.findByText('Copied 2 job links.');
});
it('does not copy partial results when collection fails', async () => {
  searchJobs.mockResolvedValueOnce({ items: [{ public_slug: 'one' }], total: 2, hasMore: true }).mockRejectedValueOnce(new Error('Network unavailable'));
  render(ShareJobLinks, props);
  await fireEvent.click(screen.getByRole('button', { name: 'Copy & share all job links' }));
  await screen.findByRole('alert');
  expect(writeText).not.toHaveBeenCalled();
  expect(screen.queryByRole('textbox')).toBeNull();
});
it('aborts in-flight collection when unmounted', async () => {
  let signal: AbortSignal | undefined;
  searchJobs.mockImplementation((_params, _limit, _offset, requestSignal) => {
    signal = requestSignal;
    return new Promise(() => {});
  });
  const view = render(ShareJobLinks, props);
  await fireEvent.click(screen.getByRole('button', { name: 'Copy & share all job links' }));
  view.unmount();
  expect(signal?.aborted).toBe(true);
  expect(writeText).not.toHaveBeenCalled();
});
