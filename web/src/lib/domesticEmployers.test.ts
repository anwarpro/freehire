import { describe, expect, it } from 'vitest';
import employers from './data/domesticEmployers.json';
import { collectionBySlug } from './collections';

const scope = new Set(collectionBySlug('bangladeshi-employers')?.params.company_slug?.split(',') ?? []);

describe('reviewed domestic employer scope', () => {
  it('covers the approved audit decisions through the existing collection', () => {
    const expected = employers.filter(e => e.decision === 'approved').flatMap(e => e.slugs);
    expect([...scope]).toEqual(expected);
    expect(scope.size).toBe(expected.length);
    expect(employers.filter(e => e.decision === 'approved').length).toBeGreaterThan(7);
  });

  it('admits reviewed local brands while refusing overseas principal employers and name collisions', () => {
    for (const slug of ['ollyo', 'authlab', 'appifylab', 'goinnovior', 'itclan-bd', '6sense-hq', 'dreekk-innovation', 'era-infotech', 'jubilee-technology', 'next-solution-lab', 'rajtech-bd', 'sheba-technologies', 'unova-software', '36-holding', 'a2-it', 'blubird-interactive', 'codeconfig', 'laralink', 'octarnal', 'w3s-cloud-technology', 'xirosoft']) expect(scope.has(slug)).toBe(true);
    for (const slug of ['6sense', 'nbdr', 'cefalo-bangladesh', 'mediusware', 'doodle', 'doodle-inc-thedoodleinc-com', 'merilsoft', 'codersquad', 'selise-digital-platforms', 'clevercreator-ai', 'techfynite', 'aqren-dev', 'bjit', 'dial2support', 'inneed-intelligent-cloud', 'inovetix', 'redorange-technologies', 'shopup', 'startise', 'unisoft-system', 'unova', 'unova-io']) expect(scope.has(slug)).toBe(false);
  });

  it('never silently promotes unresolved or rejected identities', () => {
    for (const employer of employers.filter(e => e.decision !== 'approved')) {
      for (const slug of employer.slugs) expect(scope.has(slug), `${employer.name}: ${slug}`).toBe(false);
    }
  });

  it('requires dated primary evidence and explicit reasons for every admitted employer', () => {
    for (const employer of employers.filter(e => e.decision === 'approved')) {
      expect(employer.slugs.length).toBeGreaterThan(0);
      expect(employer.reviewedOn).toMatch(/^\d{4}-\d{2}-\d{2}$/);
      expect(employer.basis.length).toBeGreaterThan(30);
      expect(employer.evidence.length).toBeGreaterThan(0);
      for (const source of employer.evidence) expect(new URL(source).protocol).toBe('https:');
      for (const slug of employer.slugs) expect(slug).toMatch(/^[a-z0-9]+(?:-[a-z0-9]+)*$/);
    }
  });
});
