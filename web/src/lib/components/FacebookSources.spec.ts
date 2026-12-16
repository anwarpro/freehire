import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import FacebookSources from './FacebookSources.svelte';
const { list, create, update } = vi.hoisted(() => ({ list: vi.fn(), create: vi.fn(), update: vi.fn() }));
vi.mock('#lib/api.js', () => ({ api: { facebookSources: list, createFacebookSource: create, updateFacebookSource: update, socialIntakeKeys: async () => ({ data: [] }) } }));
const row = { id: 1, name: 'Find Web Developer Bangladesh', url: 'https://www.facebook.com/groups/findwebdeveloperbd/', enabled: true, collection_method: 'external', version: 2, last_attempt_at: null, last_success_at: null, last_error: '', last_jobs: 0, last_posts: 0, last_unreadable: 0, last_run_id: '' };
const meta = { provider: 'external', configured: false, message: 'Facebook API scraping is disabled. Museboard pushes posts through external intake.', max_posts: 20, max_charge_usd: 0.1, interval_hours: 6 };
beforeEach(() => { vi.resetAllMocks(); list.mockResolvedValue({ data: [row], meta }); create.mockResolvedValue(row); update.mockResolvedValue(row); });
describe('Facebook admin sources', () => {
  it('shows Museboard push intake with scraping disabled', async () => {
    render(FacebookSources);
    expect(await screen.findByText(/Museboard push intake/)).toBeTruthy();
    expect(screen.getByText(/Facebook API scraping is disabled/)).toBeTruthy();
    expect(screen.queryByText(/Maximum Apify charge/)).toBeNull();
  });
  it('adds a group URL and refreshes the saved list', async () => {
    render(FacebookSources);
    await screen.findByRole('heading', { name: 'Find Web Developer Bangladesh' });
    await fireEvent.input(screen.getByLabelText('Source name'), { target: { value: 'NextIntern' } });
    await fireEvent.input(screen.getByLabelText('Facebook group URL'), { target: { value: 'https://www.facebook.com/groups/nextintern/' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Add source' }));
    await waitFor(() => expect(create).toHaveBeenCalledWith({ name: 'NextIntern', url: 'https://www.facebook.com/groups/nextintern/' }));
    await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
    expect((screen.getByLabelText('Source name') as HTMLInputElement).value).toBe('');
  });
  it('pauses a source with its current version', async () => {
    render(FacebookSources);
    await fireEvent.click(await screen.findByRole('button', { name: 'Pause' }));
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, { name: row.name, enabled: false, expected_version: 2 }));
  });
  it('does not present retired scraper failures as push failures', async () => {
    list.mockResolvedValue({ data: [{ ...row, last_error: 'Facebook requires sign-in' }], meta });
    render(FacebookSources);
    expect(await screen.findByText('External push source · Scraping disabled')).toBeTruthy();
    expect(screen.queryByText('Facebook requires sign-in')).toBeNull();
    expect(screen.queryByText('Collecting')).toBeNull();
  });
  it('does not imply an old scraping reservation will restart', async () => {
    list.mockResolvedValue({ data: [{ ...row, last_error: 'collection_pending' }], meta });
    render(FacebookSources);
    expect(await screen.findByText('External push source · Scraping disabled')).toBeTruthy();
    expect(screen.queryByText('Awaiting collection result')).toBeNull();
    expect(screen.queryByText('Collection needs attention')).toBeNull();
  });
  it('preserves the form and shows a duplicate rejection', async () => {
    create.mockRejectedValue(new Error('This Facebook page is already saved'));
    render(FacebookSources);
    await screen.findByRole('heading', { name: 'Find Web Developer Bangladesh' });
    await fireEvent.input(screen.getByLabelText('Source name'), { target: { value: 'Duplicate' } });
    await fireEvent.input(screen.getByLabelText('Facebook group URL'), { target: { value: row.url } });
    await fireEvent.click(screen.getByRole('button', { name: 'Add source' }));
    expect((await screen.findByRole('alert')).textContent).toContain('already saved');
    expect((screen.getByLabelText('Source name') as HTMLInputElement).value).toBe('Duplicate');
  });
});
