import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import LinkedInSources from './LinkedInSources.svelte';
const { list, create, update } = vi.hoisted(() => ({ list: vi.fn(), create: vi.fn(), update: vi.fn() }));
vi.mock('#lib/api.js', () => ({ api: { linkedInSources: list, createLinkedInSource: create, updateLinkedInSource: update } }));
const row = { id: 1, name: 'Talent Mesh Tech', url: 'https://www.linkedin.com/company/talent-mesh-tech/posts/', enabled: true, version: 2, last_attempt_at: null, last_success_at: null, last_error: '', last_jobs: 0 };
const meta = { provider: 'apify', configured: false, message: 'Configure APIFY_TOKEN in the server and tools environment.', max_posts: 20, max_charge_usd: 0.1, interval_hours: 6 };
beforeEach(() => { vi.resetAllMocks(); list.mockResolvedValue({ data: [row], meta }); create.mockResolvedValue(row); update.mockResolvedValue(row); });
describe('LinkedIn admin sources', () => {
  it('shows Apify setup and run limits', async () => {
    render(LinkedInSources);
    expect(await screen.findByText(/^Apify collection · Setup required$/)).toBeTruthy();
    expect(screen.getByText(/Configure APIFY_TOKEN/)).toBeTruthy();
    expect(screen.getByText(/Maximum Apify charge: \$0.10/)).toBeTruthy();
  });
  it('adds a company URL and refreshes the saved list', async () => {
    render(LinkedInSources);
    await screen.findByText('Talent Mesh Tech');
    await fireEvent.input(screen.getByLabelText('Source name'), { target: { value: 'NextIntern' } });
    await fireEvent.input(screen.getByLabelText('LinkedIn page URL'), { target: { value: 'https://www.linkedin.com/company/nextintern-bangladesh/posts/' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Add source' }));
    await waitFor(() => expect(create).toHaveBeenCalledWith({ name: 'NextIntern', url: 'https://www.linkedin.com/company/nextintern-bangladesh/posts/' }));
    await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
    expect((screen.getByLabelText('Source name') as HTMLInputElement).value).toBe('');
  });
  it('pauses a source with its current version', async () => {
    render(LinkedInSources);
    await fireEvent.click(await screen.findByRole('button', { name: 'Pause' }));
    await waitFor(() => expect(update).toHaveBeenCalledWith(1, { name: row.name, enabled: false, expected_version: 2 }));
  });
  it('shows access failure details without reporting success', async () => {
    list.mockResolvedValue({ data: [{ ...row, last_error: 'LinkedIn requires sign-in' }], meta });
    render(LinkedInSources);
    expect(await screen.findByText('Collection failed')).toBeTruthy();
    expect(screen.getByText('LinkedIn requires sign-in')).toBeTruthy();
    expect(screen.queryByText('Collecting')).toBeNull();
  });
  it('shows an unfinished paid reservation as awaiting a result', async () => {
    list.mockResolvedValue({ data: [{ ...row, last_error: 'collection_pending' }], meta });
    render(LinkedInSources);
    expect(await screen.findByText('Awaiting collection result')).toBeTruthy();
    expect(screen.queryByText('Collection failed')).toBeNull();
  });
  it('preserves the form and shows a duplicate rejection', async () => {
    create.mockRejectedValue(new Error('This LinkedIn page is already saved'));
    render(LinkedInSources);
    await screen.findByText('Talent Mesh Tech');
    await fireEvent.input(screen.getByLabelText('Source name'), { target: { value: 'Duplicate' } });
    await fireEvent.input(screen.getByLabelText('LinkedIn page URL'), { target: { value: row.url } });
    await fireEvent.click(screen.getByRole('button', { name: 'Add source' }));
    expect((await screen.findByRole('alert')).textContent).toContain('already saved');
    expect((screen.getByLabelText('Source name') as HTMLInputElement).value).toBe('Duplicate');
  });
});
