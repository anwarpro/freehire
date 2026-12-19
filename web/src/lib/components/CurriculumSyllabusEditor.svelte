<script lang="ts">
  import { onMount } from 'svelte';
  import { api, ApiError } from '#lib/api.js';
  import type { CurriculumSettings, CurriculumSyllabus, CurriculumSyllabusSummary, CurriculumTopic } from '#lib/curriculum.js';
  import { Button } from '#lib/ui/index.js';
  let { settings, onSaved }: { settings: CurriculumSettings; onSaved: (value: CurriculumSettings) => void } = $props();
  let track = $state(''); let label = $state(''); let cohort = $state(''); let source = $state('');
  let current = $state<CurriculumSyllabus | null>(null);
  let history = $state<CurriculumSyllabusSummary[]>([]);
  let topics = $state<CurriculumTopic[]>([]);
  let busy = $state(false); let publishing = $state(false); let error = $state(''); let notice = $state(''); let conflict = $state(false);
  let baseVersion = $state(0);
  let alive = false; let generation = 0; let timer: ReturnType<typeof setTimeout> | undefined; let abort: AbortController | undefined;
  const field = 'w-full rounded-md border border-border bg-background px-3 py-2 text-sm';
  const list = (value: string) => value.split('\n').map((v) => v.trim()).filter(Boolean);
  async function refreshHistory() { try { const rows = await api.curriculumSyllabuses(); if (alive) history = rows ?? []; } catch { if (alive) error = 'Could not load curriculum drafts. Reopen this panel to retry.'; } }
  function changed() {
    generation++; abort?.abort(); clearTimeout(timer); current = null; topics = []; busy = false; error = ''; notice = ''; conflict = false;
    if (source.trim().length >= 40 && track.trim() && label.trim()) timer = setTimeout(() => { void start(); }, 1200);
  }
  function choose(value: string) { const selected = settings.config.tracks.find((t) => t.id === value); track = selected?.id ?? ''; label = selected?.label ?? ''; changed(); }
  function accept(value: CurriculumSyllabus) { current = value; topics = structuredClone(value.analysis.topics); }
  async function process(value: CurriculumSyllabus, token: number) {
    let next = value;
    while (alive && token === generation && next.status !== 'ready') {
      if (next.status === 'failed') throw new Error(next.error || 'Analysis failed. Resume to retry the unfinished section.');
      if (next.status === 'queued' || (next.status === 'processing' && next.lease_until && new Date(next.lease_until).getTime() < Date.now())) {
        abort = new AbortController();
        await api.analyzeCurriculumSyllabus(next.id, abort.signal);
      }
      await new Promise((resolve) => setTimeout(resolve, 2000));
      if (!alive || token !== generation) return;
      next = await api.curriculumSyllabus(next.id);
      if (!alive || token !== generation) return;
      accept(next);
    }
    if (alive && token === generation) { notice = 'Analysis ready. Review the taught skills and evidence, then publish to update job levels.'; await refreshHistory(); }
  }
  async function start() {
    if (busy || !track.trim() || !label.trim() || source.trim().length < 40) return;
    clearTimeout(timer); const token = ++generation; busy = true; error = ''; notice = ''; conflict = false; baseVersion = settings.version;
    try {
      const value = await api.createCurriculumSyllabus({ track_id: track.trim(), label: label.trim(), cohort: cohort.trim(), source });
      if (!alive || token !== generation) return;
      accept(value); await process(value, token);
    } catch (e) { if (alive && token === generation) error = e instanceof Error ? e.message : 'Curriculum analysis failed. Your pasted text is kept.'; }
    finally { if (alive && token === generation) busy = false; }
  }
  async function resume(id: number) {
    clearTimeout(timer); abort?.abort(); const token = ++generation; busy = true; error = ''; notice = ''; conflict = false; baseVersion = settings.version;
    try {
      const value = await api.curriculumSyllabus(id, true); if (!alive || token !== generation) return;
      track = value.track_id; label = value.label; cohort = value.cohort; source = value.source; accept(value);
      if (value.status !== 'ready') await api.analyzeCurriculumSyllabus(value.id);
      await process({ ...value, status: value.status === 'failed' ? 'processing' : value.status }, token);
    } catch (e) { if (alive && token === generation) error = e instanceof Error ? e.message : 'Could not resume the curriculum analysis.'; }
    finally { if (alive && token === generation) busy = false; }
  }
  async function reloadVersion() {
    try { const latest = await api.curriculumSettings(); if (alive) { baseVersion = latest.version; conflict = false; error = ''; notice = 'Latest mapping loaded. Your analysis edits are kept; review before publishing again.'; } }
    catch { if (alive) error = 'Could not load the latest mapping.'; }
  }
  async function publish() {
    if (!current || publishing || busy || conflict) return;
    publishing = true; error = '';
    try { const result = await api.publishCurriculumSyllabus(current.id, baseVersion, { topics }); if (alive) { baseVersion = result.version; onSaved(result); notice = 'Curriculum published. Automatic job levels will refresh as the matching worker processes jobs.'; await refreshHistory(); } }
    catch (e) { if (alive) { conflict = e instanceof ApiError && e.status === 409; error = conflict ? 'The curriculum mapping changed elsewhere. Your analysis edits are kept. Load the latest mapping before publishing.' : e instanceof Error ? e.message : 'Could not publish the curriculum.'; } }
    finally { if (alive) publishing = false; }
  }
  onMount(() => { alive = true; baseVersion = settings.version; void refreshHistory(); return () => { alive = false; generation++; clearTimeout(timer); abort?.abort(); }; });
</script>
<section class="space-y-4 rounded-lg border border-border p-4" aria-label="AI curriculum analysis">
  <div><h2 class="text-lg font-semibold">Analyze a full curriculum</h2><p class="mt-1 text-sm text-muted-foreground">Name the level, then paste the full syllabus or course JSON export. AI analysis starts automatically. Review and publish when ready. Analysis continues in the background. Saved progress can be resumed after an interruption.</p></div>
  <label class="block text-sm">Existing level or new level<select disabled={publishing} class={field} onchange={(e) => choose(e.currentTarget.value)}><option value="">Create a new level</option>{#each settings.config.tracks as t (t.id)}<option value={t.id}>{t.label}</option>{/each}</select></label>
  <div class="grid gap-3 sm:grid-cols-3">
    <label class="text-sm">Level ID<input disabled={publishing} class={field} bind:value={track} oninput={changed} pattern={'[a-z][a-z0-9_-]{1,39}'} placeholder="l1" /></label>
    <label class="text-sm">Level name<input disabled={publishing} class={field} bind:value={label} oninput={changed} maxlength="100" placeholder="L1" /></label>
    <label class="text-sm">Batch or version<input disabled={publishing} class={field} bind:value={cohort} oninput={changed} maxlength="120" placeholder="Batch 12" /></label>
  </div>
  <label class="block text-sm">Full curriculum<textarea disabled={publishing} class={field} rows="8" bind:value={source} oninput={changed} spellcheck="false" placeholder="Paste the complete curriculum here"></textarea></label>
  <p class="text-xs text-muted-foreground">Analysis uses your paid AI access. Up to four new drafts per day; completed sections are reused on retry.</p>
  {#if busy}<p role="status">Analyzing curriculum… {current ? `${current.completed_sections} / ${current.total_sections} sections complete` : 'Saving draft'}</p>{/if}
  {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
  {#if notice}<p role="status" class="text-sm">{notice}</p>{/if}
  <div class="flex flex-wrap gap-2"><Button variant="outline" onclick={() => current && current.status !== 'ready' ? void resume(current.id) : void start()} disabled={busy || publishing || !track.trim() || !label.trim() || source.trim().length < 40}>{current && current.status !== 'ready' ? 'Resume analysis' : 'Analyze curriculum'}</Button>{#if conflict}<Button variant="outline" onclick={reloadVersion}>Load latest mapping (keep analysis)</Button>{/if}</div>
  {#if current?.status === 'ready'}
    <p class="text-sm">{topics.length} taught skills · {current.cohort || 'No batch specified'} · all {current.total_sections} sections analyzed</p>
    {#each topics as topic, i (i)}
      <details class="space-y-3 rounded-md border border-border p-3"><summary class="cursor-pointer font-medium">{topic.name} · {topic.depth}</summary>
        <label class="block text-sm">Skill name<input disabled={publishing} class={field} bind:value={topic.name} maxlength="80" /></label>
        <label class="block text-sm">Taught depth<select disabled={publishing} class={field} bind:value={topic.depth}><option value="unspecified">Unspecified</option><option value="introduction">Introduction</option><option value="practiced">Practiced in exercises</option><option value="applied">Applied in projects</option></select></label>
        <label class="block text-sm">Job skill aliases (one per line)<textarea disabled={publishing} class={field} value={topic.aliases.join('\n')} oninput={(e) => topic.aliases = list(e.currentTarget.value)} rows="3"></textarea></label>
        <label class="block text-sm">Taught subtopics (one per line)<textarea disabled={publishing} class={field} value={topic.subtopics.join('\n')} oninput={(e) => topic.subtopics = list(e.currentTarget.value)} rows="4"></textarea></label>
        <label class="block text-sm">Exact syllabus evidence (one excerpt per line)<textarea disabled={publishing} class={field} value={topic.evidence.join('\n')} oninput={(e) => topic.evidence = list(e.currentTarget.value)} rows="4"></textarea></label>
        <Button variant="ghost" onclick={() => topics = topics.filter((_, index) => index !== i)} disabled={publishing}>Remove this skill</Button>
      </details>
    {/each}
    <Button variant="outline" onclick={() => topics = [...topics, { name: '', aliases: [], subtopics: [], depth: 'unspecified', evidence: [] }]} disabled={publishing}>Add a taught skill with evidence</Button>
    <Button onclick={publish} disabled={publishing || busy || conflict || !topics.length}>{publishing ? 'Publishing…' : 'Publish curriculum and refresh job levels'}</Button>
  {/if}
  <details><summary class="cursor-pointer text-sm font-medium">Saved curriculum drafts and versions</summary><ul class="mt-3 space-y-2">{#each history as row (row.id)}<li class="flex flex-wrap items-center gap-2 text-sm"><span>{row.label} · {row.cohort || 'No batch'} · {row.status} · {row.completed_sections}/{row.total_sections}{row.published_version ? ` · published mapping ${row.published_version}` : ''}</span><Button variant="outline" onclick={() => void resume(row.id)} disabled={busy || publishing}>{row.status === 'ready' ? 'Review version' : 'Resume saved analysis'}</Button></li>{/each}</ul></details>
</section>
