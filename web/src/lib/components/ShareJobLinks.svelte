<script lang="ts">
  import { onDestroy } from 'svelte';
  import { resolve } from '$app/paths';
  import { api } from '#lib/api.js';
  import { collectJobLinks } from '#lib/jobLinks.js';
  import type { Job } from '#lib/types.js';
  import { Button, Dialog } from '#lib/ui/index.js';

  let { params, origin, include }: {
    params: string;
    origin: string;
    include: (job: Job) => boolean;
  } = $props();
  let open = $state(false);
  let busy = $state(false);
  let progress = $state(0);
  let links = $state<string[]>([]);
  let message = $state('');
  let error = $state('');
  let canShare = $state(false);
  let controller: AbortController | null = null;
  const text = $derived(links.join('\n'));

  function cancel() {
    controller?.abort();
    controller = null;
  }
  onDestroy(cancel);
  $effect(() => {
    if (!open) cancel();
  });

  async function copy() {
    message = '';
    try {
      await navigator.clipboard.writeText(text);
      message = `Copied ${links.length} job links.`;
    } catch {
      message = 'Clipboard access is unavailable. Select and copy the links below.';
    }
  }

  async function prepare() {
    cancel();
    const request = new AbortController();
    controller = request;
    open = true;
    busy = true;
    progress = 0;
    links = [];
    message = '';
    error = '';
    canShare = typeof navigator.share === 'function';
    try {
      const result = await collectJobLinks({
        params: new URLSearchParams(params), search: api.searchJobs, signal: request.signal,
        jobUrl: (slug) => new URL(resolve('/jobs/[slug]', { slug }), origin).href,
        include, onProgress: (count) => (progress = count),
      });
      if (request.signal.aborted) return;
      links = result;
      if (links.length) await copy();
    } catch (cause) {
      if (!request.signal.aborted) error = cause instanceof Error ? cause.message : 'Could not collect job links. Please try again.';
    } finally {
      if (controller === request) busy = false;
    }
  }

  async function share() {
    message = '';
    try {
      await navigator.share({ title: 'Job opportunities', text });
    } catch (cause) {
      if (!(cause instanceof Error && cause.name === 'AbortError')) {
        message = 'Sharing is unavailable. Copy the links below instead.';
      }
    }
  }
</script>

<Button type="button" variant="outline" size="sm" onclick={prepare}>Copy &amp; share all job links</Button>
<Dialog bind:open title="Share filtered job links" class="sm:max-w-xl">
  {#if busy}
    <p role="status" class="text-sm">Collecting links across all matching pages… {progress} jobs checked.</p>
    <Button type="button" variant="outline" class="mt-3" onclick={() => (open = false)}>Cancel</Button>
  {:else if error}
    <p role="alert" class="text-sm text-destructive">{error}</p>
    <Button type="button" variant="outline" class="mt-3" onclick={prepare}>Try again</Button>
  {:else if links.length}
    <p class="mb-3 text-sm">{links.length} unique job links from all matching pages.</p>
    <textarea aria-label="Filtered job links" readonly value={text} rows="10"
      class="w-full select-text rounded-lg border border-input bg-background p-3 text-sm"
      onfocus={(event) => event.currentTarget.select()}></textarea>
    <div class="mt-3 flex flex-wrap gap-2">
      <Button type="button" onclick={copy}>Copy all links</Button>
      {#if canShare}<Button type="button" variant="outline" onclick={share}>Share…</Button>{/if}
    </div>
    <p role="status" class="mt-2 text-sm text-muted-foreground">{message}</p>
  {:else}
    <p role="status" class="text-sm">No matching job links to share.</p>
  {/if}
</Dialog>
