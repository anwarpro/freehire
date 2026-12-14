import { describe, expect, it, vi } from 'vitest';
import { createApi } from './api.js';

describe('company candidate write requests', () => {
  it.each(['preview', 'import', 'review'] as const)('sends %s as authenticated JSON accepted by the backend', async (operation) => {
    const fetcher = vi.fn<typeof fetch>().mockImplementation(async (_url, init) => {
      // Fiber's body parser refuses the browser's text/plain fallback for these routes.
      if (new Headers(init?.headers).get('Content-Type') !== 'application/json') {
        return new Response(JSON.stringify({ error: 'Invalid CSV request' }), { status: 400 });
      }
      return new Response(JSON.stringify({ data: {} }), { status: 200 });
    });
    const client = createApi(fetcher);
    const upload = { filename: 'companies.csv', csv: '\ufeffCompany Name,Company Website,Facebook / LinkedIn URL\r\nAcme,https://acme.test,\r\n' };
    const review = { display_name: 'Acme', status: 'needs_research' as const, notes: 'Confirm the official domain', expected_version: 2, source_kind: '', source_id: 0 };
    if (operation === 'preview') await client.previewCompanyImport(upload);
    else if (operation === 'import') await client.importCompanies(upload);
    else await client.reviewCompanyCandidate(7, review);
    const path = operation === 'preview' ? '/imports/preview' : operation === 'import' ? '/imports' : '/7';
    expect(fetcher).toHaveBeenCalledWith(`/api/v1/moderation/company-candidates${path}`, expect.objectContaining({
      method: operation === 'review' ? 'PATCH' : 'POST', credentials: 'include',
      headers: expect.objectContaining({ 'Content-Type': 'application/json' }),
      body: JSON.stringify(operation === 'review' ? review : upload),
    }));
  });
});
