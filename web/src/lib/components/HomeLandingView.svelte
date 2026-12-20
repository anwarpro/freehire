<script lang="ts">
  import { page } from '$app/state';
  import Pagination from './Pagination.svelte';
  import { goto } from '$app/navigation';
  import { resolve } from '$app/paths';
  import { ArrowRight, Globe2, Search, ShieldCheck } from '@lucide/svelte';
  import FilterModal from './filters/FilterModal.svelte';
  import HeaderSearch from './HeaderSearch.svelte';
  import { HOME_JOBS_QUERY, HOME_JOB_PAGE_SIZE } from '#lib/homeJobs.js';
  import JobRow from './JobRow.svelte';
  import { ROLE_PLACEHOLDER } from '#lib/placeholderRoles.js';
  import { api } from '#lib/api.js';
  import { browseQuery } from '#lib/browseTarget.js';
  import { emptyFilters, filtersToParams } from '#lib/facetModel.js';
  import type { StagedFilters } from '#lib/stagedFilters.svelte.js';
  import { Button } from '#lib/ui/index.js';
  import type { CatalogScale, FacetCounts, Job } from '#lib/types.js';

  // Reuse the shared search and filter navigation; this page owns presentation only.
  let {
    counts,
    scale,
    recentJobs = null,
    recentJobsTotal = 0,
    jobsPage = 1,
  }: {
    /** Unfiltered facet counts for search controls and experience totals; null if unavailable. */
    counts: FacetCounts | null;
    /** How big the catalogue is, or null when the call failed. */
    scale: CatalogScale | null;
    /** Junior-first jobs from reviewed Bangladeshi employers; null if search is unavailable. */
    recentJobs?: Job[] | null;
    recentJobsTotal?: number;
    jobsPage?: number;
  } = $props();

  function feedHref(param: string, value: string): string {
    return `${resolve('/jobs')}?${browseQuery({ facets: [[param, value]] })}&sort=developer`;
  }

  const experienceLevels = [
    { value: 'junior', label: 'Junior level' },
    { value: 'middle', label: 'Mid level' },
    { value: 'senior', label: 'Senior level' },
  ] as const;

  // An absent distribution means unavailable, while an absent value within a
  // successful distribution means no matching jobs. Keep those states distinct.
  const seniorityCounts = $derived(counts?.facets?.seniority);

  type Figure = { value: string; label: string };

  /** One catalogue figure, or nothing at all. A cold stats snapshot answers with an
   *  estimated open-job count and zeroes the figures that exist only in the database,
   *  so a zero here is an ABSENT measurement — and a homepage that says "0 companies"
   *  is worse than one that says nothing. Same rule /open applies to the same
   *  snapshot. */
  function figure(value: number | undefined, label: string): Figure | null {
    if (!value) return null;
    return { value: value.toLocaleString('en-US'), label };
  }

  const figures = $derived(
    [
      // The de-duplicated count, the one /jobs shows — `open_jobs` counts a posting
      // once per board carrying it, so it overstates the catalogue a click below opens.
      figure(scale?.unique_open_jobs, 'unique jobs'),
      figure(scale?.companies, 'companies'),
      figure(scale?.sources, 'sources'),
      figure(scale?.ats_platforms, 'ATS platforms'),
    ].filter((f) => f !== null),
  );

  /** The All-filters modal, hosted here rather than by a list — there is no list.
   *
   *  Everywhere else this modal NARROWS what is already on screen, so it writes into
   *  that page's URL-synced store as you pick. Here it COMPOSES a search: it is seeded
   *  empty, edits nothing, and its footer hands back the staged selection, which
   *  becomes the query the feed opens with. `seed` and `onApply` are the modal's own
   *  provisions for exactly this — the same pair the profile editor uses. */
  let filtersOpen = $state(false);

  /** The distribution behind the modal's controls, recomputed as the selection moves.
   *
   *  Not optional decoration: a DYNAMIC facet — Skills, City, Job language, Source —
   *  has no compiled option list at all. FacetSection builds its entire list from this
   *  map (see its `def.dynamic` branch), so without it those four panes are empty
   *  selects with nothing to pick. The page's own `counts` cannot serve: the SSR call
   *  asks only for the category, country and seniority summaries.
   *
   *  `disjunctive` so each facet's numbers ignore its own selection — the same call
   *  every other host of this modal makes. */
  const stagedCounts = (params: URLSearchParams) =>
    api.facetCounts(params, { disjunctive: true });

  /** How many postings the staged selection would open, for the footer's Apply — read
   *  off the same count call rather than a one-row search, the way /analytics does. */
  const previewCount = (params: URLSearchParams) =>
    api.facetCounts(params).then((c) => c.total);

  function searchWithFilters(staged: StagedFilters) {
    filtersOpen = false;
    const query = filtersToParams(staged.value).toString();
    // eslint-disable-next-line svelte/no-navigation-without-resolve -- query appended to a resolved path
    void goto(query ? `${resolve('/jobs')}?${query}` : resolve('/jobs'));
  }

  const steps = [
    { icon: Search, title: 'Find your direction', text: 'Search by role, company or the skills you are building.' },
    { icon: ShieldCheck, title: 'Get the full picture', text: 'Read the requirements, location and original source before you decide.' },
    { icon: ArrowRight, title: 'Take the next step', text: 'Open the employer’s listing and apply directly at the source.' },
  ];
</script>

<section class="landing-hero relative -mx-4 px-4 pb-12 pt-14 sm:pb-16 sm:pt-20">
  <div class="relative z-10 mx-auto flex max-w-3xl flex-col items-center text-center">
    <p class="mb-6 inline-flex items-center gap-2 rounded-full border border-brand/30 bg-brand-muted px-4 py-2 text-xs font-medium text-brand-strong">
      <span class="size-1.5 rounded-full bg-brand" aria-hidden="true"></span>
      YOUR SKILLS. YOUR NEXT CHAPTER.
    </p>
    <h1 class="text-balance text-4xl font-semibold leading-tight tracking-tight sm:text-6xl">
      Build your future.<br />
      <span class="text-brand-strong">Find your next opportunity.</span>
    </h1>
    <p class="mt-6 max-w-xl text-pretty text-base leading-relaxed text-muted-foreground sm:text-lg">
      Explore tech roles in Bangladesh and beyond. Find opportunities for your
      skills, discover what comes next, and apply straight at the source.
    </p>
    <div class="mt-8 flex flex-wrap justify-center gap-3">
      <Button href={resolve('/jobs')} variant="cta" size="lg">
        Browse jobs <ArrowRight class="size-4" />
      </Button>
      <Button href={feedHref('work_mode', 'remote')} variant="outline" size="lg">
        <Globe2 class="size-4" /> Explore remote roles
      </Button>
    </div>
    <div class="relative z-30 mt-10 flex w-full rounded-2xl border border-brand/30 bg-card p-2 shadow-lg shadow-brand/5 sm:p-3">
      <HeaderSearch
        placeholder={ROLE_PLACEHOLDER}
        label="Search jobs, companies and skills"
        size="hero"
        {counts}
        onOpenFilters={() => (filtersOpen = true)}
      />
    </div>
    <p class="mt-4 text-xs leading-relaxed text-muted-foreground">
      Search by job title, company or skill. Use filters to narrow your next move.
    </p>
  </div>
</section>

<section aria-labelledby="experience-heading" class="py-8 sm:py-10">
  <div class="mb-6">
    <p class="mb-2 text-xs font-medium uppercase tracking-widest text-brand-strong">YOUR EXPERIENCE. YOUR OPPORTUNITIES.</p>
    <h2 id="experience-heading" class="text-2xl font-semibold tracking-tight sm:text-3xl">Jobs by experience level</h2>
    <p class="mt-2 text-sm text-muted-foreground">Explore junior, mid and senior opportunities, with relevant developer roles first.</p>
  </div>
  <nav aria-label="Browse by experience level" class="grid grid-cols-1 gap-3 sm:grid-cols-3">
    {#each experienceLevels as level (level.value)}
      <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- feedHref resolves /jobs and serializes the existing seniority filter -->
      <a href={feedHref('seniority', level.value)} class="group rounded-2xl border border-border bg-card p-5 transition-colors hover:border-brand hover:bg-brand-muted">
        <span class="flex items-center justify-between gap-3">
          <span class="text-base font-semibold">{level.label}</span>
          <ArrowRight class="size-4 shrink-0 text-muted-foreground transition-colors group-hover:text-brand-strong" />
        </span>
        {#if seniorityCounts !== undefined}
          <span class="mt-3 block text-3xl font-semibold tabular-nums tracking-tight">{(seniorityCounts[level.value] ?? 0).toLocaleString('en-US')}</span>
          <span class="mt-1 block text-sm text-muted-foreground">jobs available</span>
        {:else}
          <span class="mt-3 block text-sm text-muted-foreground">Count temporarily unavailable</span>
        {/if}
      </a>
    {/each}
  </nav>
</section>

{#if figures.length > 0}
  <section aria-label="The catalogue today" class="my-6 rounded-2xl border border-border bg-card px-6 py-7 sm:px-8">
    <dl class="grid grid-cols-2 gap-6 sm:grid-cols-4">
      {#each figures as f (f.label)}
        <div class="flex flex-col-reverse gap-1">
          <dt class="text-sm text-muted-foreground">{f.label}</dt>
          <dd class="text-2xl font-semibold tabular-nums tracking-tight sm:text-3xl">{f.value}</dd>
        </div>
      {/each}
    </dl>
  </section>
{/if}

<section aria-labelledby="recent-jobs-heading" class="py-8 sm:py-10">
  <div class="mb-6 flex flex-wrap items-end justify-between gap-3">
    <div>
      <p class="mb-2 text-xs font-medium uppercase tracking-widest text-brand-strong">FRESH OPPORTUNITIES</p>
      <h2 id="recent-jobs-heading" class="scroll-mt-20 text-2xl font-semibold tracking-tight sm:text-3xl">Jobs at Bangladeshi companies</h2>
      <p class="mt-2 text-sm text-muted-foreground">Frontend, backend and related developer jobs from Bangladeshi companies. Intern and junior roles first, newest within each level.</p>
    </div>
    <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- query appended to the resolved jobs route -->
    <a href={`${resolve('/jobs')}?${HOME_JOBS_QUERY}`} class="inline-flex items-center gap-2 text-sm font-medium text-brand-strong hover:underline">
      View all jobs <ArrowRight class="size-4" />
    </a>
  </div>
  {#if recentJobs === null}
    <p class="rounded-2xl border border-border bg-card p-6 text-sm text-muted-foreground">Recent jobs are temporarily unavailable. View all jobs to try again.</p>
  {:else if recentJobs.length === 0}
    <p class="rounded-2xl border border-border bg-card p-6 text-sm text-muted-foreground">No matching developer jobs from reviewed Bangladeshi companies are available right now. Check back soon.</p>
  {:else}
    <ul aria-label="Jobs at Bangladeshi companies" class="flex flex-col gap-3">
      {#each recentJobs as job (job.public_slug)}
        <li class="min-w-0"><JobRow {job} /></li>
      {/each}
    </ul>
  {/if}
  {#if recentJobs !== null && recentJobs.length > 0 && recentJobsTotal > 0}
    <p class="mt-5 text-center text-sm text-muted-foreground">
      Showing {(jobsPage - 1) * HOME_JOB_PAGE_SIZE + 1}–{(jobsPage - 1) * HOME_JOB_PAGE_SIZE + recentJobs.length} of {recentJobsTotal} jobs
    </p>
  {/if}
  {#if recentJobs !== null}
    <Pagination current={jobsPage} total={Math.max(1, Math.ceil(recentJobsTotal / HOME_JOB_PAGE_SIZE))}
      pathname={page.url.pathname} params={new URLSearchParams(page.url.search)} pageParam="jobs_page"
      anchor="recent-jobs-heading" label="Bangladeshi job pages" />
  {/if}
</section>

<!-- Live company/job arrivals are disabled here to avoid confusion with the recent jobs list. -->

<section aria-labelledby="how-heading" class="pb-14 pt-10 sm:pb-20 sm:pt-14">
  <p class="text-xs font-medium uppercase tracking-widest text-brand-strong">YOUR NEXT MOVE, MADE SIMPLER</p>
  <h2 id="how-heading" class="mt-3 text-2xl font-semibold tracking-tight sm:text-3xl">From exploring to applying.</h2>
  <div class="mt-7 grid gap-6 sm:grid-cols-3">
    {#each steps as step, i (step.title)}
      <div class="border-t border-border pt-5">
        <div class="mb-4 flex items-center justify-between text-brand-strong">
          <step.icon class="size-5" />
          <span class="text-xs tabular-nums">0{i + 1}</span>
        </div>
        <h3 class="text-base font-semibold">{step.title}</h3>
        <p class="mt-2 text-sm leading-relaxed text-muted-foreground">{step.text}</p>
      </div>
    {/each}
  </div>
</section>

<FilterModal
  seed={emptyFilters()}
  {counts}
  {stagedCounts}
  {previewCount}
  open={filtersOpen}
  onClose={() => (filtersOpen = false)}
  applyLabel="Search jobs"
  onApply={searchWithFilters}
/>

<style>
  .landing-hero::before {
    content: '';
    position: absolute;
    inset: 0;
    pointer-events: none;
    background:
      radial-gradient(ellipse at 50% 12%, color-mix(in srgb, var(--brand) 18%, transparent), transparent 65%),
      linear-gradient(color-mix(in srgb, var(--brand) 6%, transparent) 1px, transparent 1px),
      linear-gradient(90deg, color-mix(in srgb, var(--brand) 6%, transparent) 1px, transparent 1px);
    background-size: auto, 3rem 3rem, 3rem 3rem;
    mask-image: linear-gradient(to bottom, black 55%, transparent);
  }
</style>
