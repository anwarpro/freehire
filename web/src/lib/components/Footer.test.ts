import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

const source = readFileSync(join(import.meta.dirname, 'Footer.svelte'), 'utf8');

describe('simplified footer', () => {
  it('keeps privacy and terms links out of compact account mode', () => {
    const start = source.indexOf('{#if !compact}');
    const end = source.indexOf('{/if}', start);
    expect(start).toBeGreaterThan(-1);
    const publicLinks = source.slice(start, end);
    expect(publicLinks).toContain("resolve('/privacy')");
    expect(publicLinks).toContain("resolve('/terms')");
  });

  it('keeps cookie preferences reachable outside the compact guard', () => {
    const end = source.indexOf('{/if}');
    expect(source.slice(end)).toContain('onclick={reopen}');
    expect(source.slice(end)).toContain('Cookie settings');
  });
});
