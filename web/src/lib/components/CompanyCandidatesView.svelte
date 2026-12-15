<script lang="ts">
  import { onMount } from 'svelte';
  import CompanyDiscoveryView from './CompanyDiscoveryView.svelte';
  import { api } from '#lib/api.js';
  import { companyEvidenceHref } from '#lib/companyCandidates.js';
  import type { CompanyCandidate, CompanyCandidateDetail, CompanyImportInput, CompanyImportPreview, CompanySourceImport, CompanySourceReference, CandidateStatus } from '#lib/companyCandidates.js';
  import { Button } from '#lib/ui/index.js';

  const field = 'w-full rounded-md border border-border bg-background px-3 py-2 text-sm';
  const statuses: CandidateStatus[] = ['imported', 'needs_research', 'reviewed', 'ignored'];
  const label = (value: string) => value.replaceAll('_', ' ');
  let rows = $state.raw<CompanyCandidate[]>([]);
  let imports = $state.raw<CompanySourceImport[]>([]);
  let input = $state.raw<CompanyImportInput | null>(null);
  let preview = $state.raw<CompanyImportPreview | null>(null);
  let detail = $state.raw<CompanyCandidateDetail | null>(null);
  let references = $state.raw<CompanySourceReference[]>([]);
  let sourceSearch = $state('');
  let reference = $state('');
  let displayName = $state('');
  let reviewStatus = $state<CandidateStatus>('imported');
  let notes = $state('');
  let search = $state('');
  let filter = $state('');
  let appliedSearch = '';
  let appliedFilter = '';
  let cursor = $state(0);
  let next = $state(0);
  let previous = $state<number[]>([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');
  let alive = false;
  let generation = 0;
  const selectedSource = $derived(references.find(r => `${r.kind}:${r.id}` === reference));
  const message = (e: unknown) => e instanceof Error ? e.message : 'Could not complete this action.';

  async function load(after = 0) {
    const token = ++generation;
    loading = true; error = ''; detail = null;
    try {
      const [page, history] = await Promise.all([api.companyCandidates(new URLSearchParams({ after: String(after), search: appliedSearch, status: appliedFilter })), api.companyImports()]);
      if (alive && token === generation) { rows = page.data; next = page.meta.next_cursor; cursor = after; imports = history; }
    } catch (e) { if (alive && token === generation) error = message(e); }
    finally { if (alive && token === generation) loading = false; }
  }
  async function chooseFile(event: Event) {
    const file = (event.target as HTMLInputElement).files?.[0];
    input = null; preview = null; notice = ''; error = '';
    if (!file) return;
    if (file.size > 2 * 1024 * 1024) { error = 'Choose a UTF-8 CSV up to 2 MB.'; return; }
    busy = true;
    try {
      // Preserve the BOM so the server hashes the original UTF-8 bytes.
      const csv = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(await file.arrayBuffer());
      if (alive) input = { filename: file.name, csv };
    } catch { if (alive) error = 'This file is not valid UTF-8 text.'; }
    finally { if (alive) busy = false; }
  }
  async function previewImport() {
    if (!input) return;
    busy = true; error = ''; notice = '';
    try { const result = await api.previewCompanyImport(input); if (alive) preview = result; }
    catch (e) { if (alive) error = message(e); }
    finally { if (alive) busy = false; }
  }
  async function importFile() {
    if (!input || !preview || preview.already_imported) return;
    busy = true; error = ''; notice = '';
    try {
      const result = await api.importCompanies(input);
      if (!alive) return;
      preview = { ...result, already_imported: true };
      notice = result.already_imported ? 'This exact file was already imported. No rows were added.' : `Imported ${result.rows} rows: ${result.new_groups} new candidate groups, ${result.existing_groups} existing groups. Collection remains unchanged.`;
      previous = []; await load();
    } catch (e) { if (alive) error = message(e); }
    finally { if (alive) busy = false; }
  }
  async function open(id: number) {
    busy = true; error = ''; notice = '';
    try {
      const result = await api.companyCandidate(id);
      if (!alive) return;
      detail = result; references = result.references; sourceSearch = '';
      displayName = result.data.display_name; reviewStatus = result.data.status; notes = result.data.notes;
      const row = result.data;
      reference = row.board_id ? `board:${row.board_id}` : row.linkedin_source_id ? `linkedin:${row.linkedin_source_id}` : row.facebook_source_id ? `facebook_group:${row.facebook_source_id}` : '';
    } catch (e) { if (alive) error = message(e); }
    finally { if (alive) busy = false; }
  }
  async function moreRows() {
    if (!detail?.meta.next_cursor) return;
    const held = detail; busy = true; error = '';
    try {
      const result = await api.companyCandidate(held.data.id, held.meta.next_cursor);
      if (alive && detail?.data.id === held.data.id) detail = { ...held, rows: [...held.rows, ...result.rows], meta: result.meta };
    } catch (e) { if (alive) error = message(e); }
    finally { if (alive) busy = false; }
  }
  async function findReferences(event: SubmitEvent) {
    event.preventDefault(); busy = true; error = '';
    try {
      const found = await api.companySourceReferences(sourceSearch.trim());
      if (alive) references = [...new Map([...references, ...found].map(r => [`${r.kind}:${r.id}`, r])).values()];
    } catch (e) { if (alive) error = message(e); }
    finally { if (alive) busy = false; }
  }
  async function save(event: SubmitEvent) {
    event.preventDefault(); if (!detail) return;
    const id = detail.data.id;
    busy = true; error = ''; notice = '';
    const [source_kind, sourceID] = reference.split(':');
    try {
      await api.reviewCompanyCandidate(id, { display_name: displayName.trim(), status: reviewStatus, notes, expected_version: detail.data.version, source_kind: source_kind || '', source_id: Number(sourceID || 0) });
      if (!alive) return;
      await load(cursor); await open(id); notice = 'Review saved. Source collection remains unchanged.';
    } catch (e) { if (alive) error = message(e); }
    finally { if (alive) busy = false; }
  }
  onMount(() => { alive = true; void load(); return () => { alive = false; generation++; }; });
</script>

<section class="space-y-6" aria-label="Company list import and review">
  <div><h2 class="text-xl font-semibold">Company lists</h2><p class="mt-2 text-sm text-muted-foreground">Import placement-company lists, check their original evidence and record a review. Name groups are provisional; a shared name or domain does not prove the same employer.</p></div>
  <CompanyDiscoveryView onReview={open} />
  <p class="rounded-lg border border-border p-3 text-sm">Importing or reviewing a company does not enable scraping, fetch its URLs or change any existing source. Use Company career pages to verify a hiring page before enabling collection.</p>
  {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
  {#if notice}<p role="status" class="text-sm">{notice}</p>{/if}
  <div class="space-y-3 rounded-lg border border-border p-4">
    <label class="flex flex-col gap-2 text-sm"><span>Company CSV</span><input type="file" accept=".csv,text/csv" onchange={chooseFile} disabled={busy || loading} /></label>
    <p class="text-sm text-muted-foreground">Bangladesh format: District, Company Name, Website / Profile, Address. Placement format: Company Name, Company Website, Facebook / LinkedIn URL. UTF-8, up to 2 MB and 10,000 rows.</p>
    <Button disabled={!input || busy || loading} onclick={previewImport}>Preview import</Button>
    {#if preview}
      <div class="space-y-2 text-sm" aria-label="Import preview">
        <p class="font-semibold">{preview.filename} · {preview.format}</p>
        <p>{preview.rows} rows · {preview.groups} name groups · {preview.new_groups} new · {preview.existing_groups} already in review registry</p>
        <p>{preview.without_url} rows without URLs · {preview.url_review} URL values need repair · {preview.conflicting_domains} groups have multiple website hosts within this file</p>
        <p class="text-muted-foreground">Original fields are retained. Website and social links remain unverified. New evidence reopens reviewed or ignored groups for research; existing review notes and source references remain.</p>
        <p class="break-all text-xs text-muted-foreground">SHA-256: {preview.hash}</p>
        {#if preview.already_imported}<p>This exact file is already imported as batch #{preview.import_id}; no repeat import is needed.</p>{/if}
        <Button disabled={busy || preview.already_imported} onclick={importFile}>Import company list</Button>
      </div>
    {/if}
  </div>

  <form class="flex flex-wrap items-end gap-3" onsubmit={(e) => { e.preventDefault(); previous = []; appliedSearch = search.trim(); appliedFilter = filter; void load(); }}>
    <label class="min-w-48 flex-1 space-y-1 text-sm"><span>Search company names</span><input class={field} bind:value={search} maxlength="200" disabled={busy || loading} /></label>
    <label class="space-y-1 text-sm"><span>Review status</span><select class={field} bind:value={filter} disabled={busy || loading}><option value="">All statuses</option>{#each statuses as status (status)}<option value={status}>{label(status)}</option>{/each}</select></label>
    <Button type="submit" variant="outline" disabled={busy || loading}>Apply filters</Button>
  </form>
  {#if loading}<p role="status">Loading company groups…</p>{:else}
    {#if !rows.length}<p>No company groups match these filters.</p>{/if}
    <ul class="space-y-2">{#each rows as row (row.id)}
      <li class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border p-3">
        <div class="min-w-0 break-words"><p class="font-semibold">{row.display_name}</p><p class="text-sm text-muted-foreground">#{row.id} · {label(row.status)} · {row.input_rows} original rows</p>
          {#if (row.website_host_count ?? 0) > 1}<p class="text-sm">Multiple website hosts: review identity before using these links.</p>{/if}
          {#if row.shared_host}<p class="text-sm">A website host also appears under another name group.</p>{/if}
        </div><Button class="h-auto min-h-9 max-w-full whitespace-normal break-words py-2" variant="outline" disabled={busy} onclick={() => open(row.id)}>Review {row.display_name}</Button>
      </li>
    {/each}</ul>
    <div class="flex gap-2"><Button variant="outline" disabled={!previous.length || busy} onclick={() => { const held = [...previous]; const after = held.pop() ?? 0; previous = held; void load(after); }}>Previous groups</Button><Button variant="outline" disabled={!next || busy} onclick={() => { previous = [...previous, cursor]; void load(next); }}>Next groups</Button></div>
  {/if}

  {#if detail}
    <section class="space-y-4 rounded-lg border border-border p-4" aria-label="Company review">
      <div class="flex justify-between gap-3"><h3 class="text-lg font-semibold">Review group #{detail.data.id}</h3><Button variant="ghost" disabled={busy} onclick={() => { detail = null; }}>Close review</Button></div>
      <p class="text-sm text-muted-foreground">A review records your assessment of this provisional group. Keep ambiguous identities in needs research. It does not merge catalogue employers or verify a hiring feed.</p>
      <form onsubmit={save} class="space-y-3">
        <label class="block space-y-1 text-sm"><span>Display company name</span><input class={field} bind:value={displayName} required maxlength="200" disabled={busy} /></label>
        <label class="block space-y-1 text-sm"><span>Assessment</span><select class={field} bind:value={reviewStatus} disabled={busy}>{#each statuses as status (status)}<option value={status}>{label(status)}</option>{/each}</select></label>
        <label class="block space-y-1 text-sm"><span>Review notes</span><textarea class={field} bind:value={notes} maxlength="8000" rows="3" disabled={busy}></textarea></label>
        <label class="block space-y-1 text-sm"><span>Existing source reference</span><select class={field} bind:value={reference} disabled={busy}><option value="">No confirmed source reference</option>{#each references as source (`${source.kind}:${source.id}`)}<option value={`${source.kind}:${source.id}`}>{source.name} · {source.kind} #{source.id} · {source.state}</option>{/each}</select></label>
        {#if selectedSource}<p class="break-all text-sm">{selectedSource.provider || selectedSource.kind}{selectedSource.board ? ` · ${selectedSource.board}` : ''}{selectedSource.region ? ` · ${selectedSource.region}` : ''}{selectedSource.url ? ` · ${selectedSource.url}` : ''}</p>{/if}
        <p class="text-xs text-muted-foreground">Suggestions may share a normalized name; confirm identity yourself. Referencing an existing source does not enable or modify it.</p>
        <Button type="submit" disabled={busy}>Save company review</Button>
      </form>
      <form onsubmit={findReferences} class="flex flex-col gap-2 sm:flex-row sm:items-end"><label class="min-w-0 flex-1 space-y-1 text-sm"><span>Find an existing source by name or URL</span><input class={field} bind:value={sourceSearch} minlength="2" maxlength="200" required disabled={busy} /></label><Button type="submit" variant="outline" disabled={busy}>Find source references</Button></form>
      <Button variant="outline" disabled={busy} onclick={() => detail && open(detail.data.id)}>Reload review</Button>
      <h4 class="font-semibold">Original input rows</h4>
      {#if detail.shared_candidates?.length}<p class="text-sm">Website hosts also occur in these provisional groups (up to 30): {detail.shared_candidates.map(c => `${c.display_name} #${c.id}`).join(', ')}. Shared hosting does not prove the same employer.</p>{/if}
      {#each detail.rows as row (row.id)}
        <article class="space-y-2 rounded border border-border p-3 text-sm">
          <p class="font-semibold">{row.filename} · CSV record {row.row_number} · batch #{row.import_id}</p>
          <p class="break-all text-xs text-muted-foreground">SHA-256: {row.content_hash}</p>
          <dl class="space-y-1">{#each Object.entries(row.raw_fields) as [name, value] (name)}<div class="grid gap-1 sm:grid-cols-[10rem_1fr]"><dt class="text-muted-foreground">{name}</dt><dd class="whitespace-pre-wrap break-words">{value || '(blank)'}</dd></div>{/each}</dl>
          {#each row.urls as raw, index (index)}<p class="break-all">{#if companyEvidenceHref(raw)}<a href={companyEvidenceHref(raw)} target="_blank" rel="external noopener noreferrer" class="underline">Open supplied link: {raw}</a>{:else}<span>Invalid or unsupported URL: {raw}</span>{/if}</p>{/each}
        </article>
      {/each}
      {#if detail.meta.next_cursor}<Button variant="outline" disabled={busy} onclick={moreRows}>Load more original rows</Button>{/if}
      <h4 class="font-semibold">Recent history</h4>
      <ul class="space-y-2 text-sm">{#each detail.events as event (event.id)}<li class="rounded border border-border p-2"><p>Version {event.version} · {event.snapshot.action === 'import' ? `Import batch #${event.snapshot.import_id}` : 'Review saved'} · {String(event.snapshot.status ?? '')} · {event.created_at} · reviewer {event.actor_id ?? 'deleted account'}</p>{#if event.snapshot.notes}<p class="whitespace-pre-wrap">{String(event.snapshot.notes)}</p>{/if}</li>{/each}</ul>
    </section>
  {/if}
  {#if imports.length}
    <details class="rounded-lg border border-border p-3"><summary class="cursor-pointer font-semibold">Recent imports</summary><ul class="mt-3 space-y-2 text-sm">{#each imports as batch (batch.id)}<li><p>#{batch.id} · {batch.filename} · {batch.row_count} rows · {batch.created_at}</p><p class="break-all text-xs text-muted-foreground">{batch.content_hash}</p></li>{/each}</ul></details>
  {/if}
</section>
