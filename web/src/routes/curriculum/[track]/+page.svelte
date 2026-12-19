<script lang="ts">
  import { page } from '$app/state';
  import { resolve } from '$app/paths';
  import JobRow from '#lib/components/JobRow.svelte';
  import Pagination from '#lib/components/Pagination.svelte';
  import Seo from '#lib/components/Seo.svelte';
  import { pageCount } from '#lib/pagination.js';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();
  const canonical = $derived(`${page.url.origin}${resolve('/curriculum/[track]', { track: data.track.id })}${data.pageNumber > 1 ? `?page=${data.pageNumber}` : ''}`);
</script>

<Seo title={`${data.track.label} curriculum jobs — PH Jobs`} description={`Explore open jobs matched to the ${data.track.label} curriculum.`} {canonical} />

<div class="mx-auto w-full max-w-6xl px-4 py-8">
  <a href={resolve('/')} class="text-sm text-brand-strong hover:underline">Home</a>
  <h1 class="mt-4 text-3xl font-semibold tracking-tight">Jobs matched to {data.track.label}</h1>
  <p class="mt-2 text-sm text-muted-foreground">Check each posting for experience, location and other requirements. A curriculum match does not guarantee eligibility.</p>
  <nav aria-label="Filter by curriculum" class="my-6 flex flex-wrap gap-2">
    {#each data.curriculum.tracks as track (track.id)}
      <a href={resolve('/curriculum/[track]', { track: track.id })} aria-current={track.id === data.track.id ? 'page' : undefined} class="rounded-xl border border-border px-4 py-2 text-sm hover:bg-brand-muted aria-[current=page]:border-brand aria-[current=page]:bg-brand-muted">{track.label}</a>
    {/each}
  </nav>
  {#if data.curriculum.updating}
    <p class="mb-4 text-sm text-muted-foreground">Matching is in progress. Results show jobs processed so far.</p>
  {/if}
  <p class="mb-4 text-sm text-muted-foreground">{data.jobs.total.toLocaleString('en-US')} matched jobs</p>
  <div class="divide-y divide-border">
    {#each data.jobs.items as job (job.public_slug)}
      <JobRow {job} />
    {:else}
      <p class="py-10 text-muted-foreground">No open jobs match this curriculum yet. Check back as matching continues.</p>
    {/each}
  </div>
  <Pagination current={data.pageNumber} total={pageCount(data.jobs.total)} pathname={resolve('/curriculum/[track]', { track: data.track.id })} params={new URLSearchParams()} />
</div>
