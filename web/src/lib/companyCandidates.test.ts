import { describe, expect, it } from 'vitest';
import { companyEvidenceHref } from './companyCandidates.js';

describe('company evidence links', () => {
  it('accepts ordinary web URLs while refusing credentials, script schemes and control characters', () => {
    expect(companyEvidenceHref('https://example.test/jobs')).toBe('https://example.test/jobs');
    for (const raw of ['javascript:alert(1)', 'data:text/html,hi', 'file:///tmp/x', 'https://user:password@example.test', 'https://example.test/\njob', 'not a url']) expect(companyEvidenceHref(raw)).toBeUndefined();
  });
});
