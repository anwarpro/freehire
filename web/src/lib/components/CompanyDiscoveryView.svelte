<script lang="ts">
  import { api } from '#lib/api.js';
  import { companyEvidenceHref } from '#lib/companyCandidates.js';
  import type { CompanyDiscoveryPage } from '#lib/companyCandidates.js';
  import { Button } from '#lib/ui/index.js';
  let { onReview }: { onReview?: (id: number) => void } = $props();
  let page = $state.raw<CompanyDiscoveryPage | null>(null);
  let automatic = $state(true);
  let filter = $state('');
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');
  let cursor = $state(0);
  const label = (s: string) => s.replaceAll('_', ' ');
  const message = (e: unknown) => e instanceof Error ? e.message : 'Could not load discovery.';
  async function refresh(after = 0) {
    busy = true; error = '';
    try { page = await api.companyDiscovery(new URLSearchParams({ state: filter, after: String(after) })); cursor = after; }
    catch (e) { error = message(e); }
    finally { busy = false; }
  }
  async function queue() {
    busy = true; error = ''; notice = '';
    try { const out = await api.queueCompanyDiscovery(automatic); notice = `Queued ${out.queued} companies. Existing tasks, ignored companies and linked sources were skipped.`; await refresh(); }
    catch (e) { error = message(e); }
    finally { busy = false; }
  }
  async function retry(id: number) {
    busy = true; error = '';
    try { await api.retryCompanyDiscovery(id, automatic); await refresh(cursor); }
    catch (e) { error = message(e); }
    finally { busy = false; }
  }
</script>

<section aria-label="Bulk career discovery" class="space-y-3 rounded-lg border border-border p-4">
  <h3 class="text-lg font-semibold">Bulk career discovery</h3>
  <p class="text-sm text-muted-foreground">Find hiring pages for imported companies in the background. Complete feeds with matching employer identity can be enabled automatically. Conflicts, unsupported pages and unproven empty templates stay in the review queue.</p>
  <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={automatic} disabled={busy} />Automatically enable verified sources</label>
  <div class="flex flex-wrap gap-2">
    <Button disabled={busy} onclick={queue}>Discover unlinked companies</Button>
    <Button variant="outline" disabled={busy} onclick={() => refresh()}>Refresh discovery</Button>
    <label class="text-sm">Discovery state <select class="rounded-md border border-border bg-background p-2" bind:value={filter} disabled={busy} onchange={() => refresh()}><option value="">All results</option>{#each ['queued', 'running', 'enabled', 'needs_review', 'failed', 'stale'] as state (state)}<option value={state}>{label(state)}</option>{/each}</select></label>
  </div>
  {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
  {#if notice}<p role="status" class="text-sm">{notice}</p>{/if}
  {#if page}
    <p class="text-sm text-muted-foreground">Discovery outcomes are historical; each source shows its current collection state below.</p>
    <p class="text-sm">{page.counts.map(c => `${label(c.state)}: ${c.total}`).join(' · ') || 'No discovery tasks yet.'}</p>
    <ul class="space-y-3">{#each page.data as row (row.candidate_id)}
      <li class="rounded-md border border-border p-3 text-sm">
        <p class="font-semibold">{row.display_name} · {label(row.state)}</p>
        {#if row.board_id}<p>Collection: {label(row.collection_state ?? 'awaiting_first_collection')}</p>{/if}
        {#if row.state === 'queued' && row.next_attempt_at}<p>Next attempt: {new Date(row.next_attempt_at).toLocaleString()}</p>{/if}
        <p>{label(row.reason)}{row.board_id ? ` · Source #${row.board_id}` : ''}{row.checked_at ? ` · Checked ${new Date(row.checked_at).toLocaleString()}` : ''}</p>
        {#if row.evidence?.input}<p>Preview: {row.evidence.active ?? 0} open · {row.evidence.closed ?? 0} expired/closed</p>{/if}
        {#each row.evidence?.hiring_urls ?? [] as url (url)}<p><a class="break-all underline" href={companyEvidenceHref(url)} target="_blank" rel="external noopener noreferrer">{url}</a></p>{/each}
        {#if onReview}<Button class="h-auto min-h-9 max-w-full whitespace-normal break-words py-2" variant="outline" disabled={busy} onclick={() => onReview?.(row.candidate_id)}>Review company {row.display_name}</Button>{/if}
        {#if !row.board_id && ['needs_review', 'failed', 'stale'].includes(row.state)}<Button class="h-auto min-h-9 max-w-full whitespace-normal break-words py-2" variant="outline" disabled={busy} onclick={() => retry(row.candidate_id)}>Retry {row.display_name}</Button>{/if}
      </li>
    {/each}</ul>
    <div class="flex gap-2"><Button variant="outline" disabled={busy || !cursor} onclick={() => refresh()}>First results</Button><Button variant="outline" disabled={busy || !page.meta.next_cursor} onclick={() => refresh(page?.meta.next_cursor)}>Next discovery results</Button></div>
  {/if}
</section>
