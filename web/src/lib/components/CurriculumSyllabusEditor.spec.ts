import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, fireEvent, cleanup } from '@testing-library/svelte';
import { ApiError } from '#lib/api.js';
import CurriculumSyllabusEditor from './CurriculumSyllabusEditor.svelte';
import type { CurriculumSettings, CurriculumSyllabus } from '#lib/curriculum.js';
const mocks = vi.hoisted(() => ({ curriculumSyllabuses: vi.fn(), curriculumSyllabus: vi.fn(), createCurriculumSyllabus: vi.fn(), analyzeCurriculumSyllabus: vi.fn(), publishCurriculumSyllabus: vi.fn(), curriculumSettings: vi.fn() }));
vi.mock('#lib/api.js', async (original) => ({ ...await original<typeof import('#lib/api.js')>(), api: mocks }));
const settings: CurriculumSettings = { version: 2, config: { tracks: [{ id: 'l1', label: 'L1', enabled: true, minimum: 1, skills: [{ name: 'React', aliases: ['react'] }] }] }, progress: { mapping_version: 2, cursor_id: 0, upper_id: 0, complete: true, processed: 0, last_run_at: null, last_error: '' } };
const source = 'Implement JavaScript and React in a complete course application project';
const draft: CurriculumSyllabus = { id: 1, track_id: 'l1', label: 'L1', cohort: 'batch-12', source, model: 'test', attempts: 0, lease_until: null, status: 'queued', error: '', created_at: '', published_at: null, published_version: null, total_sections: 1, completed_sections: 0, analysis: { topics: [] } };
const ready: CurriculumSyllabus = { ...draft, status: 'ready', completed_sections: 1, analysis: { topics: [{ name: 'React', aliases: ['react'], subtopics: ['components'], depth: 'applied', evidence: [source] }] } };
beforeEach(() => { vi.useFakeTimers(); vi.resetAllMocks(); mocks.curriculumSyllabuses.mockResolvedValue([]); mocks.createCurriculumSyllabus.mockResolvedValue(draft); mocks.analyzeCurriculumSyllabus.mockResolvedValue({ ...draft, status: 'processing' }); mocks.curriculumSyllabus.mockResolvedValue(ready); mocks.publishCurriculumSyllabus.mockResolvedValue({ ...settings, version: 3 }); mocks.curriculumSettings.mockResolvedValue({ ...settings, version: 4 }); });
afterEach(() => { cleanup(); vi.useRealTimers(); });
async function paste() {
  await fireEvent.input(screen.getByLabelText('Level ID'), { target: { value: 'l1' } });
  await fireEvent.input(screen.getByLabelText('Level name'), { target: { value: 'L1' } });
  await fireEvent.input(screen.getByLabelText('Batch or version'), { target: { value: 'batch-12' } });
  await fireEvent.input(screen.getByLabelText('Full curriculum'), { target: { value: source } });
  await vi.advanceTimersByTimeAsync(1200);
  await vi.advanceTimersByTimeAsync(2000);
}
describe('full curriculum analysis', () => {
  it('automatically analyzes a paste, shows evidence, and publishes only on request', async () => {
    const onSaved = vi.fn(); render(CurriculumSyllabusEditor, { settings, onSaved }); await paste();
    expect(mocks.createCurriculumSyllabus).toHaveBeenCalledWith({ track_id: 'l1', label: 'L1', cohort: 'batch-12', source });
    expect(mocks.analyzeCurriculumSyllabus).toHaveBeenCalledOnce();
    expect(screen.getByText('React · applied')).toBeTruthy();
    expect(mocks.publishCurriculumSyllabus).not.toHaveBeenCalled();
    await fireEvent.click(screen.getByText('React · applied'));
    expect((screen.getByLabelText('Exact syllabus evidence (one excerpt per line)') as HTMLTextAreaElement).value).toBe(source);
    await fireEvent.click(screen.getByRole('button', { name: 'Publish curriculum and refresh job levels' }));
    expect(mocks.publishCurriculumSyllabus).toHaveBeenCalledWith(1, 2, ready.analysis);
    expect(onSaved).toHaveBeenCalledOnce();
  });
  it('keeps the pasted input and allows resuming after a provider failure', async () => {
    mocks.curriculumSyllabus.mockResolvedValue({ ...draft, status: 'failed', error: 'Analysis failed. Retry this section.' });
    render(CurriculumSyllabusEditor, { settings, onSaved: vi.fn() }); await paste();
    expect(screen.getByRole('alert').textContent).toContain('Analysis failed');
    expect((screen.getByLabelText('Full curriculum') as HTMLTextAreaElement).value).toBe(source);
    expect(screen.getByRole('button', { name: 'Resume analysis' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Publish curriculum and refresh job levels' })).toBeNull();
  });
  it('preserves analysis edits through publication conflicts', async () => {
    mocks.publishCurriculumSyllabus.mockRejectedValueOnce(new ApiError(409, 'Changed'));
    render(CurriculumSyllabusEditor, { settings, onSaved: vi.fn() }); await paste();
    await fireEvent.click(screen.getByText('React · applied'));
    await fireEvent.input(screen.getByLabelText('Skill name'), { target: { value: 'React components' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Publish curriculum and refresh job levels' }));
    expect(screen.getByRole('alert').textContent).toContain('edits are kept');
    await fireEvent.click(screen.getByRole('button', { name: 'Load latest mapping (keep analysis)' }));
    expect((screen.getByLabelText('Skill name') as HTMLInputElement).value).toBe('React components');
    await fireEvent.click(screen.getByRole('button', { name: 'Publish curriculum and refresh job levels' }));
    expect(mocks.publishCurriculumSyllabus.mock.calls[1]?.[1]).toBe(4);
  });
  it('ignores an old analysis result after the pasted syllabus changes', async () => {
    let resolve!: (value: CurriculumSyllabus) => void;
    mocks.createCurriculumSyllabus.mockReturnValue(new Promise<CurriculumSyllabus>((done) => { resolve = done; }));
    render(CurriculumSyllabusEditor, { settings, onSaved: vi.fn() });
    await fireEvent.input(screen.getByLabelText('Level ID'), { target: { value: 'l1' } });
    await fireEvent.input(screen.getByLabelText('Level name'), { target: { value: 'L1' } });
    await fireEvent.input(screen.getByLabelText('Full curriculum'), { target: { value: source } });
    await vi.advanceTimersByTimeAsync(1200);
    await fireEvent.input(screen.getByLabelText('Full curriculum'), { target: { value: 'A different curriculum draft that should not be overwritten by an old response.' } });
    resolve(ready); await vi.advanceTimersByTimeAsync(1);
    expect(screen.queryByText('React · applied')).toBeNull();
    expect(mocks.analyzeCurriculumSyllabus).not.toHaveBeenCalled();
  });
});
