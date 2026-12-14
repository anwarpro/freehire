import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError } from '#lib/api.js';
import CompanyCandidatesView from './CompanyCandidatesView.svelte';

const mocks = vi.hoisted(() => ({ companyCandidates: vi.fn(), companyImports: vi.fn(), previewCompanyImport: vi.fn(), importCompanies: vi.fn(), companyCandidate: vi.fn(), reviewCompanyCandidate: vi.fn(), companySourceReferences: vi.fn() }));
vi.mock('#lib/api.js', async (original) => ({ ...await original<typeof import('#lib/api.js')>(), api: mocks }));
const candidate = { id: 7, name_key: 'acme', display_name: 'Acme', status: 'needs_research', notes: 'Conflicting domains', version: 3, board_id: null, linkedin_source_id: null, facebook_source_id: null, input_rows: 2, website_host_count: 2, shared_host: true };
const preview = { filename: 'companies.csv', hash: 'original-bytes', format: 'bangladesh', rows: 2, groups: 1, new_groups: 0, existing_groups: 1, without_url: 0, url_review: 1, conflicting_domains: 1, already_imported: false, import_id: 0 };
beforeEach(() => {
  vi.resetAllMocks();
  mocks.companyCandidates.mockResolvedValue({ data: [candidate], meta: { next_cursor: 0 } });
  mocks.companyImports.mockResolvedValue([]);
  mocks.previewCompanyImport.mockResolvedValue(preview);
  mocks.importCompanies.mockResolvedValue({ ...preview, import_id: 8 });
  mocks.companyCandidate.mockResolvedValue({ data: candidate, rows: [{ id: 1, row_number: 3, filename: 'companies.csv', import_id: 2, content_hash: 'abc', raw_fields: { 'Company Name': 'ACME Original', Address: 'Dhaka', 'Website / Profile': 'javascript:alert(1)' }, urls: ['javascript:alert(1)', 'https://acme.test'] }], references: [{ kind: 'board', id: 9, name: 'Acme Limited', state: 'active', url: 'https://acme.test/jobs' }], events: [], meta: { next_cursor: 0 } });
  mocks.reviewCompanyCandidate.mockResolvedValue({ ...candidate, version: 4 });
});
async function file(csv = '\ufeffDistrict,Company Name,Website / Profile,Address\nDhaka,Acme,https://acme.test,\n') {
  const chosen = new File([csv], 'companies.csv', { type: 'text/csv' });
  Object.defineProperty(chosen, 'arrayBuffer', { value: async () => new TextEncoder().encode(csv).buffer });
  await fireEvent.change(screen.getByLabelText('Company CSV'), { target: { files: [chosen] } });
  await waitFor(() => expect(screen.getByRole('button', { name: 'Preview import' }).hasAttribute('disabled')).toBe(false));
}

describe('company candidate import and review', () => {
  it('requires preview, preserves BOM and invalidates preview when the file changes', async () => {
    render(CompanyCandidatesView);
    await screen.findByRole('button', { name: 'Review Acme' });
    expect(screen.queryByRole('button', { name: 'Import company list' })).toBeNull();
    await file(); await fireEvent.click(screen.getByRole('button', { name: 'Preview import' }));
    await screen.findByText('companies.csv · bangladesh');
    expect(mocks.previewCompanyImport.mock.calls[0]?.[0].csv.startsWith('\ufeff')).toBe(true);
    expect(mocks.importCompanies).not.toHaveBeenCalled();
    await fireEvent.click(screen.getByRole('button', { name: 'Import company list' }));
    await screen.findByText(/Imported 2 rows/);
    expect(screen.getByRole('button', { name: 'Import company list' }).hasAttribute('disabled')).toBe(true);
    await file('District,Company Name,Website / Profile,Address\nDhaka,Another,,\n');
    expect(screen.queryByRole('button', { name: 'Import company list' })).toBeNull();
  });
  it('shows immutable provenance and conflicts, refuses executable links and preserves a refused review', async () => {
    mocks.reviewCompanyCandidate.mockRejectedValue(new ApiError(409, 'Company changed; reload before saving'));
    render(CompanyCandidatesView);
    await fireEvent.click(await screen.findByRole('button', { name: 'Review Acme' }));
    await screen.findByRole('region', { name: 'Company review' });
    expect(screen.getByText('ACME Original')).toBeTruthy();
    expect(screen.getByText(/Multiple website hosts/)).toBeTruthy();
    expect(screen.queryByRole('link', { name: /javascript/ })).toBeNull();
    expect(screen.getByRole('link', { name: /Open supplied link/ }).getAttribute('href')).toBe('https://acme.test/');
    await fireEvent.input(screen.getByLabelText('Review notes'), { target: { value: 'Check the sister company first' } });
    await fireEvent.change(screen.getByLabelText('Existing source reference'), { target: { value: 'board:9' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Save company review' }));
    expect(await screen.findByRole('alert')).toHaveProperty('textContent', 'Company changed; reload before saving');
    expect((screen.getByLabelText('Review notes') as HTMLTextAreaElement).value).toBe('Check the sister company first');
    expect(mocks.reviewCompanyCandidate).toHaveBeenCalledWith(7, expect.objectContaining({ source_kind: 'board', source_id: 9, expected_version: 3 }));
  });
  it('disables an exact previously imported file and keeps import errors visible', async () => {
    mocks.previewCompanyImport.mockResolvedValue({ ...preview, already_imported: true, import_id: 4 });
    render(CompanyCandidatesView); await screen.findByRole('button', { name: 'Review Acme' });
    await file(); await fireEvent.click(screen.getByRole('button', { name: 'Preview import' }));
    await screen.findByText(/already imported as batch #4/);
    expect(screen.getByRole('button', { name: 'Import company list' }).hasAttribute('disabled')).toBe(true);
  });
});
