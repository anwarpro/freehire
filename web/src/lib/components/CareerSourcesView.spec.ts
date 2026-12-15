import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '#lib/api.js';
import CareerSourcesView from './CareerSourcesView.svelte';
const mocks = vi.hoisted(() => ({ listCareerSources: vi.fn(), previewCareerSource: vi.fn(), enableCareerSource: vi.fn(), pauseCareerSource: vi.fn() }));
vi.mock('#lib/api.js', async (original) => ({ ...await original<typeof import('#lib/api.js')>(), api: mocks }));
vi.mock('$app/paths', () => ({ resolve: (path: string) => path }));
const seed = { company: 'Example BD', url: 'https://example.test/careers' };
const preview = { provider: 'careerpage', board: seed.url, active: 2, closed: 1, samples: [{ title: 'Python Engineer', url: 'https://example.test/job/1', closed: false }] };
beforeEach(() => {
  vi.resetAllMocks();
  mocks.listCareerSources.mockResolvedValue({ data: [], shortlist: [seed, { company: 'Blocked BD', url: 'https://blocked.test', fallback: 'Access could not be verified.' }] });
  mocks.previewCareerSource.mockResolvedValue(preview);
  mocks.enableCareerSource.mockResolvedValue(undefined);
  mocks.pauseCareerSource.mockResolvedValue(undefined);
});
async function configure() { await fireEvent.click(await screen.findByRole('button', { name: 'Configure Example BD' })); }
async function verify() { await fireEvent.click(screen.getByRole('button', { name: 'Preview collection' })); await screen.findByRole('region', { name: 'Collection preview' }); }

describe('company career source management', () => {
  it('requires a fresh preview before enabling and queues collection', async () => {
    render(CareerSourcesView); await configure();
    const enable = screen.getByRole('button', { name: 'Enable collection' });
    expect(enable.hasAttribute('disabled')).toBe(true);
    await verify(); expect(screen.getByRole('link', { name: 'Python Engineer ↗' }).getAttribute('href')).toBe('https://example.test/job/1');
    await fireEvent.click(enable);
    await waitFor(() => expect(mocks.enableCareerSource).toHaveBeenCalledWith(seed));
    expect(await screen.findByRole('status')).toBeTruthy();
  });
  it('invalidates the preview when the URL changes', async () => {
    render(CareerSourcesView); await configure(); await verify();
    await fireEvent.input(screen.getByLabelText('Career page URL'), { target: { value: 'https://different.test/jobs' } });
    expect(screen.getByRole('button', { name: 'Enable collection' }).hasAttribute('disabled')).toBe(true);
  });
  it('preserves the draft on a refusal and labels manual fallbacks', async () => {
    mocks.previewCareerSource.mockRejectedValue(new ApiError(422, 'Could not verify this page'));
    render(CareerSourcesView); await configure();
    await fireEvent.click(screen.getByRole('button', { name: 'Preview collection' }));
    expect((await screen.findByRole('alert')).textContent).toContain('Could not verify this page');
    expect((screen.getByLabelText('Career page URL') as HTMLInputElement).value).toBe(seed.url);
    expect(screen.getByText('Access could not be verified.')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Configure Blocked BD' })).toBeNull();
  });
  it('shows failures and pauses a collection', async () => {
    mocks.listCareerSources.mockResolvedValue({ shortlist: [], data: [{ ...seed, id: 12, provider: 'careerpage', board: seed.url, status: 'pending', state: 'collection_failed', last_run_at: null, last_success_at: null, failures: 2, last_ingested_count: 0 }] });
    render(CareerSourcesView);
    expect(await screen.findByText(/Collection failed/)).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: 'Pause collection' }));
    await waitFor(() => expect(mocks.pauseCareerSource).toHaveBeenCalledWith(12));
  });
});

it('preserves employer category mappings and blocks malformed edits after a preview', async () => {
  const config = { links: 'a.job', title: 'h1', body: 'article', category: '.category', category_map: { SQA: 'qa' } };
  mocks.listCareerSources.mockResolvedValue({ shortlist: [], data: [{ ...seed, config, id: 12, provider: 'careerpage', board: seed.url, status: 'retired', state: 'paused' }] });
  render(CareerSourcesView);
  await fireEvent.click(await screen.findByRole('button', { name: 'Configure again' }));
  expect((screen.getByLabelText('Employer category CSS selector') as HTMLInputElement).value).toBe('.category');
  await verify();
  expect(mocks.previewCareerSource).toHaveBeenCalledWith(expect.objectContaining({ config: expect.objectContaining(config) }));
  expect(screen.getByRole('button', { name: 'Enable collection' }).hasAttribute('disabled')).toBe(false);
  await fireEvent.input(screen.getByLabelText('Category label mappings (JSON)'), { target: { value: '{broken' } });
  expect(screen.getByRole('alert').textContent).toContain('JSON object');
  expect(screen.getByRole('button', { name: 'Enable collection' }).hasAttribute('disabled')).toBe(true);
  expect(screen.getByRole('button', { name: 'Preview collection' }).hasAttribute('disabled')).toBe(true);
  await fireEvent.input(screen.getByLabelText('Category label mappings (JSON)'), { target: { value: '{"SQA":"qa"}' } });
  await fireEvent.input(screen.getByLabelText('Employer category CSS selector'), { target: { value: '' } });
  expect(screen.getByRole('alert').textContent).toContain('require an employer category selector');
  expect(screen.getByRole('button', { name: 'Enable collection' }).hasAttribute('disabled')).toBe(true);
});

it('round-trips the explicit English deadline format through preview', async () => {
  const config = { links: 'a.job', title: 'h1', body: 'article', deadline: '.deadline', deadline_format: 'english_date', deadline_timezone: 'Asia/Dhaka' };
  mocks.listCareerSources.mockResolvedValue({ shortlist: [], data: [{ ...seed, config, id: 12, provider: 'careerpage', board: seed.url, status: 'retired', state: 'paused' }] });
  render(CareerSourcesView);
  await fireEvent.click(await screen.findByRole('button', { name: 'Configure again' }));
  expect((screen.getByLabelText('Deadline format') as HTMLSelectElement).value).toBe('english_date');
  await verify();
  expect(mocks.previewCareerSource).toHaveBeenCalledWith(expect.objectContaining({ config: expect.objectContaining(config) }));
});

it('preserves application status notices and blocks invalid states after preview', async () => {
  const config = { links: 'a.job', title: 'h1', body: 'article', status: 'aside', status_map: { 'Apply for this position': 'open', 'Applications are currently closed': 'closed' } };
  mocks.listCareerSources.mockResolvedValue({ shortlist: [], data: [{ ...seed, config, id: 12, provider: 'careerpage', board: seed.url, status: 'retired', state: 'paused' }] });
  render(CareerSourcesView);
  await fireEvent.click(await screen.findByRole('button', { name: 'Configure again' }));
  await verify();
  expect(mocks.previewCareerSource).toHaveBeenCalledWith(expect.objectContaining({ config: expect.objectContaining(config) }));
  await fireEvent.input(screen.getByLabelText('Application status notice mappings (JSON)'), { target: { value: '{"Applications are closed":"maybe"}' } });
  expect(screen.getByRole('alert').textContent).toContain('open or closed');
  expect(screen.getByRole('button', { name: 'Enable collection' }).hasAttribute('disabled')).toBe(true);
  expect(screen.getByRole('button', { name: 'Preview collection' }).hasAttribute('disabled')).toBe(true);
});

it('round-trips structured metadata and requires a new preview after changing it', async () => {
 const config = { links: 'a.job', title: 'h1', body: 'article', structured_metadata: true };
 mocks.listCareerSources.mockResolvedValue({ shortlist: [], data: [{ ...seed, config, id: 12, provider: 'careerpage', board: seed.url, status: 'retired', state: 'paused' }] });
 render(CareerSourcesView);
 await fireEvent.click(await screen.findByRole('button', { name: 'Configure again' }));
 const option=screen.getByLabelText('Retain matching structured job metadata') as HTMLInputElement;
 expect(option.checked).toBe(true);
 await verify();
 expect(mocks.previewCareerSource).toHaveBeenCalledWith(expect.objectContaining({config:expect.objectContaining(config)}));
 await fireEvent.click(option);
 expect(screen.getByRole('button',{name:'Enable collection'}).hasAttribute('disabled')).toBe(true);
});

it('preserves a reviewed company label and invalidates preview on edits', async () => {
 const config = { reviewed_company: true };
 mocks.listCareerSources.mockResolvedValue({ shortlist: [], data: [{ ...seed, company:'Example (example.test)', config, id:12, provider:'careerpage', board:seed.url, status:'retired', state:'paused' }] });
 render(CareerSourcesView);
 await fireEvent.click(await screen.findByRole('button',{name:'Configure again'}));
 expect((screen.getByLabelText('Use the reviewed company label') as HTMLInputElement).checked).toBe(true);
 await verify();
 expect(mocks.previewCareerSource).toHaveBeenCalledWith(expect.objectContaining({company:'Example (example.test)',config:expect.objectContaining(config)}));
 await fireEvent.input(screen.getByLabelText('Company name'),{target:{value:'Other verified label'}});
 expect(screen.getByRole('button',{name:'Enable collection'}).hasAttribute('disabled')).toBe(true);
});
