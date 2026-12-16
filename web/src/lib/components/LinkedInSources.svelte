<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '#lib/api.js';
  import type { LinkedInSource, LinkedInCollectionSettings } from '#lib/linkedinSources.js';
  import { Button } from '#lib/ui/index.js';
  let rows = $state.raw<LinkedInSource[]>([]);
  let settings = $state.raw<LinkedInCollectionSettings | null>(null);
  let name = $state('');
  let url = $state('');
  let loading = $state(true);
  let saving = $state(false);
  let error = $state('');
  let alive = false;
  const fieldClass = 'w-full rounded-md border border-border bg-background px-3 py-2 text-sm';
  async function load() {
    loading = true; error = '';
    try { const result = await api.linkedInSources(); if (alive) { rows = result.data; settings = result.meta; } }
    catch (e) { if (alive) error = e instanceof Error ? e.message : 'Could not load LinkedIn sources.'; }
    finally { if (alive) loading = false; }
  }
  async function add(event: SubmitEvent) {
    event.preventDefault(); saving = true; error = '';
    try {
      await api.createLinkedInSource({ name: name.trim(), url: url.trim() });
      if (!alive) return;
      name = ''; url = ''; await load();
    } catch (e) { if (alive) error = e instanceof Error ? e.message : 'Could not add source.'; }
    finally { if (alive) saving = false; }
  }
  async function toggle(row: LinkedInSource) {
    saving = true; error = '';
    try {
      await api.updateLinkedInSource(row.id, { name: row.name, enabled: !row.enabled, expected_version: row.version });
      if (alive) await load();
    } catch (e) { if (alive) error = e instanceof Error ? e.message : 'Could not update source. Refresh and try again.'; }
    finally { if (alive) saving = false; }
  }
  function date(value: string | null) { return value ? new Date(value).toLocaleString() : 'Never'; }
  onMount(() => { alive = true; void load(); return () => { alive = false; }; });
</script>
<section class="space-y-5" aria-label="LinkedIn scraping sources">
  <div><h2 class="text-xl font-semibold">LinkedIn scraping sources</h2><p class="mt-2 text-sm text-muted-foreground">Add company pages, company posts pages, or groups. Enabled sources are checked during scheduled LinkedIn collection.</p></div>
  <p class="rounded-lg border border-border p-3 text-sm">Only publicly readable text posts can be collected. Pages requiring sign-in show an error. Image-only vacancies and private group posts need manual job intake. Collected jobs link to the original post.</p>
  {#if settings}
    <div class="rounded-lg border border-border p-3 text-sm" role="status">
      <p class="font-semibold">{settings.provider === 'apify' ? 'Apify collection' : 'Direct public collection'} · {settings.configured ? 'Configured' : 'Setup required'}</p>
      {#if settings.message}<p class="mt-1">{settings.message}</p>{/if}
      <p class="mt-1">Up to {settings.max_posts} posts per source, at least {settings.interval_hours} hours between attempts.{settings.provider === 'apify' ? ` Maximum Apify charge: $${settings.max_charge_usd.toFixed(2)} per source run.` : ''}</p>
      {#if settings.provider === 'apify'}
        <p class="mt-2">Job search runs at most once every 24 hours: Bangladesh first, then Asian countries, with international jobs included. Each batch searches Bangladesh, one rotating Asian country and one rotating international country, up to 60 jobs from the past week. All automatic Apify collection shares a $0.50 daily and $15 monthly budget. Sources pause when the budget is reached.</p>
      {/if}
    </div>
  {/if}
  <form onsubmit={add} class="space-y-3 rounded-lg border border-border p-4">
    <label class="block space-y-1 text-sm"><span>Source name</span><input class={fieldClass} bind:value={name} required maxlength="120" placeholder="Company or group name" /></label>
    <label class="block space-y-1 text-sm"><span>LinkedIn page URL</span><input class={fieldClass} type="url" bind:value={url} required maxlength="500" placeholder="https://www.linkedin.com/company/example/" /></label>
    <Button type="submit" disabled={saving || loading}>{saving ? 'Saving…' : 'Add source'}</Button>
  </form>
  {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
  <Button variant="outline" disabled={saving || loading} onclick={load}>Refresh status</Button>
  {#if loading}<p role="status">Loading sources…</p>{/if}
  {#if !loading && !rows.length && !error}<p>No LinkedIn sources have been added.</p>{/if}
  <ul class="space-y-3">
    {#each rows as row (row.id)}
      <li class="space-y-2 rounded-lg border border-border p-4">
        <div class="flex flex-wrap items-start justify-between gap-3"><div><h3 class="font-semibold">{row.name}</h3><a class="break-all text-sm underline" href={row.url} target="_blank" rel="external noopener noreferrer">{row.url}</a></div><Button variant="outline" disabled={saving || loading} onclick={() => toggle(row)}>{row.enabled ? 'Pause' : 'Enable'}</Button></div>
        <p class="text-sm">{!row.enabled ? 'Paused' : row.last_error === 'collection_pending' ? 'Awaiting collection result' : row.last_error ? 'Collection failed' : row.last_success_at ? 'Collecting' : 'Awaiting first collection'}</p>
        <dl class="grid gap-2 text-sm text-muted-foreground sm:grid-cols-3"><div><dt>Last attempt</dt><dd>{date(row.last_attempt_at)}</dd></div><div><dt>Last success</dt><dd>{date(row.last_success_at)}</dd></div><div><dt>Jobs saved on last attempt</dt><dd>{row.last_jobs}</dd></div></dl>
        {#if row.last_error}<p class="break-words text-sm text-destructive">{row.last_error === 'collection_pending' ? 'Collection started. Refresh to see the result; an interrupted attempt retries after the configured interval.' : row.last_error}</p>{/if}
      </li>
    {/each}
  </ul>
</section>
