<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '#lib/api.js';
  import { Button } from '#lib/ui/index.js';
  import type { FacebookSource } from '#lib/facebookSources.js';
  let { sources, onchange }: { sources: FacebookSource[]; onchange: () => Promise<void> } = $props();
  let keys = $state.raw<Awaited<ReturnType<typeof api.socialIntakeKeys>>['data']>([]);
  let selected = $state<number[]>([]);
  let confirmed = $state(false);
  let name = $state('Muse public-group pilot');
  let limit = $state(100);
  let token = $state('');
  let showToken = $state(false);
  let copied = $state(false);
  let busy = $state(false);
  let error = $state('');
  let alive = false;
  async function load() {
    try { const result = await api.socialIntakeKeys(); if (alive) keys = result.data; }
    catch (e) { if (alive) error = e instanceof Error ? e.message : 'Could not load intake keys.'; }
  }
  async function create(event: SubmitEvent) {
    event.preventDefault(); busy = true; error = ''; token = ''; showToken = false; copied = false;
    try {
      const result = await api.createSocialIntakeKey({ name, source_ids: selected, daily_limit: limit, public_groups_confirmed: confirmed });
      if (alive) { token = result.token; await load(); await onchange(); }
    } catch (e) { if (alive) error = e instanceof Error ? e.message : 'Could not create intake key.'; }
    finally { if (alive) busy = false; }
  }
  async function revoke(id: number) {
    busy = true; error = ''; token = '';
    try { await api.revokeSocialIntakeKey(id); await load(); }
    catch (e) { if (alive) error = e instanceof Error ? e.message : 'Could not revoke intake key.'; }
    finally { if (alive) busy = false; }
  }
  async function copyKey() {
    try { await navigator.clipboard.writeText(token); if (alive) copied = true; }
    catch { if (alive) error = 'Clipboard unavailable. Show the key and copy it manually.'; }
  }
  onMount(() => { alive = true; void load(); return () => { alive = false; token = ''; }; });
</script>

<section aria-label="External intake keys" class="space-y-3 rounded-lg border border-border p-4">
  <h3 class="font-semibold">Muse and external intake</h3>
  <p class="text-sm text-muted-foreground">Create an intake-only key for public groups you have verified. Selected groups switch from Apify to external collection. Keys expire after 30 days; revoking a key leaves external collection selected.</p>
  <form onsubmit={create} class="space-y-3">
    <label class="block text-sm">Key name<input bind:value={name} required maxlength="80" class="mt-1 w-full rounded-md border border-border bg-background p-2" /></label>
    <fieldset class="space-y-2"><legend class="text-sm">Allowed public groups</legend>
      {#each sources.filter(source => source.enabled) as source (source.id)}
        <label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:group={selected} value={source.id} />{source.name}</label>
      {/each}
    </fieldset>
    <label class="block text-sm">Daily post limit<input type="number" min="1" max="1000" required bind:value={limit} class="ml-2 w-24 rounded-md border border-border bg-background p-2" /></label>
    <label class="flex items-start gap-2 text-sm"><input type="checkbox" required bind:checked={confirmed} />I verified these groups are public and authorize their hiring posts to be processed by HireMe.</label>
    <Button type="submit" disabled={busy || !selected.length || !confirmed}>Create intake key</Button>
  </form>
  {#if token}
    <div role="status" class="space-y-2 rounded-md border border-border p-3">
      <p class="text-sm">Copy this key into Muse's secure credential store. It is shown only now and is not saved in this browser.</p>
      <label class="block text-sm">New intake key<input type={showToken ? 'text' : 'password'} readonly value={token} autocomplete="off" class="mt-1 w-full rounded-md border border-border bg-background p-2 font-mono" /></label>
      <Button variant="outline" onclick={copyKey}>{copied ? 'Copied' : 'Copy key'}</Button>
      <Button variant="outline" onclick={() => { showToken = !showToken; }}>{showToken ? 'Mask key' : 'Show key'}</Button>
      <Button variant="outline" onclick={() => { token = ''; }}>Hide key</Button>
    </div>
  {/if}
  {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
  <ul class="space-y-2 text-sm">
    {#each keys as key (key.id)}
      <li class="flex flex-wrap items-center justify-between gap-2"><span>{key.name} · {key.token_prefix}… · {key.daily_limit}/day · {key.revoked_at ? 'Revoked' : `Expires ${new Date(key.expires_at).toLocaleDateString()}`}</span>{#if !key.revoked_at}<Button variant="outline" disabled={busy} onclick={() => revoke(key.id)}>Revoke</Button>{/if}</li>
    {/each}
  </ul>
</section>
