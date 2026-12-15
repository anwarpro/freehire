import { fireEvent, render, screen } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import CompanyDiscoveryView from './CompanyDiscoveryView.svelte';
const mocks = vi.hoisted(() => ({ companyDiscovery: vi.fn(), queueCompanyDiscovery: vi.fn(), retryCompanyDiscovery: vi.fn() }));
vi.mock('#lib/api.js', () => ({ api: mocks }));
beforeEach(() => { vi.clearAllMocks(); mocks.queueCompanyDiscovery.mockResolvedValue({ queued: 12, automatic: true }); mocks.retryCompanyDiscovery.mockResolvedValue({ queued: 1 }); mocks.companyDiscovery.mockResolvedValue({ data: [{ candidate_id: 7, display_name: 'Acme', state: 'needs_review', reason: 'role_employer_mismatch', evidence: { hiring_urls: ['javascript:alert(1)', 'https://acme.example/careers'] } }], counts: [{ state: 'needs_review', total: 1 }], meta: { next_cursor: 0 } }); });
describe('bulk career discovery', () => {
  it('queues automatic discovery explicitly and displays review exceptions without executing imported URLs', async () => {
    render(CompanyDiscoveryView);
    expect(mocks.companyDiscovery).not.toHaveBeenCalled();
    await fireEvent.click(screen.getByRole('button', { name: 'Discover unlinked companies' }));
    expect(await screen.findByText(/Queued 12 companies/)).toBeTruthy();
    expect(mocks.queueCompanyDiscovery).toHaveBeenCalledWith(true);
    expect(await screen.findByText('role employer mismatch')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'https://acme.example/careers' }).getAttribute('href')).toBe('https://acme.example/careers');
    expect(screen.getByText('javascript:alert(1)').getAttribute('href')).toBeNull();
    await fireEvent.click(screen.getByRole('button', { name: 'Retry Acme' }));
    expect(mocks.retryCompanyDiscovery).toHaveBeenCalledWith(7, true);
  });
  it('supports discovery without activation and leaves queue failures visible', async () => {
    render(CompanyDiscoveryView);
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Automatically enable verified sources' }));
    mocks.queueCompanyDiscovery.mockRejectedValue(new Error('Queue unavailable'));
    await fireEvent.click(screen.getByRole('button', { name: 'Discover unlinked companies' }));
    expect(mocks.queueCompanyDiscovery).toHaveBeenCalledWith(false);
    expect(await screen.findByRole('alert')).toHaveProperty('textContent', 'Queue unavailable');
  });
});

it('shows a paused canary as paused and does not offer to retry a linked source', async () => {
  mocks.companyDiscovery.mockResolvedValue({ data: [{ candidate_id: 7, display_name: 'Acme', state: 'enabled', collection_state: 'paused', board_id: 9, reason: 'verified_and_enabled', evidence: {} }], counts: [{ state: 'enabled', total: 1 }], meta: { next_cursor: 0 } });
  render(CompanyDiscoveryView);
  await fireEvent.click(screen.getByRole('button', { name: 'Refresh discovery' }));
  expect(await screen.findByText('Collection: paused')).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Retry Acme' })).toBeNull();
});
