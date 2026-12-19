<script lang="ts">
  import { page } from '$app/state';
  import Pagination from './Pagination.svelte';
  import { goto } from '$app/navigation';
  import { resolve } from '$app/paths';
  import { ArrowRight, BriefcaseBusiness, Globe2, Search, ShieldCheck } from '@lucide/svelte';
  import FilterModal from './filters/FilterModal.svelte';
  import HeaderSearch from './HeaderSearch.svelte';
  import { HOME_JOBS_QUERY, HOME_JOB_PAGE_SIZE } from '#lib/homeJobs.js';
  import JobRow from './JobRow.svelte';
  import { ROLE_PLACEHOLDER } from '#lib/placeholderRoles.js';
  import { api } from '#lib/api.js';
  import { browseQuery, planForSuggestion } from '#lib/browseTarget.js';
  import type { ApplyPlan } from '#lib/apiSuggestions.js';
  import { countryLabel } from '#lib/facets.js';
  import { emptyFilters, filtersToParams } from '#lib/facetModel.js';
  import type { StagedFilters } from '#lib/stagedFilters.svelte.js';
  import { starterSuggestions } from '#lib/suggestions.js';
  import { Button } from '#lib/ui/index.js';
  import type { CatalogScale, FacetCounts, Job, PublicCurriculum } from '#lib/types.js';

  // Reuse the shared search and filter navigation; this page owns presentation only.
  let {
    counts,
    curriculum = null,
    scale,
    recentJobs = null,
    recentJobsTotal = 0,
    jobsPage = 1,
  }: {
    /** The unfiltered category, country and seniority distributions, or null when the call
     *  failed. Feeds both rows of chips below and — handed to the box — the empty
     *  dropdown's starting points, so the two cannot disagree about what the catalogue
     *  holds. */
    counts: FacetCounts | null;
    curriculum?: PublicCurriculum | null;
    /** How big the catalogue is, or null when the call failed. */
    scale: CatalogScale | null;
    /** Junior-first jobs from reviewed Bangladeshi employers; null if search is unavailable. */
    recentJobs?: Job[] | null;
    recentJobsTotal?: number;
    jobsPage?: number;
  } = $props();

  /** How many shortcuts each row draws. The dropdown offers ten crafts; six and three
   *  are what fit on ONE line each at 1280px, measured rather than guessed — every chip
   *  carries a six-digit count, so eight of them wrapped to three lines and pushed the
   *  catalogue's own figures off the first screen. Those figures are the argument this
   *  page makes; the shortcuts are a convenience, so the shortcuts give way. */
  const CHIP_LIMIT = 6;
  const COUNTRY_CHIP_LIMIT = 3;

  type Chip = { href: string; label: string; count?: number };

  /** Where a chip goes, serialized by the same `browseQuery` a pick in the dropdown
   *  navigates through — so the link and the control that offers it cannot come to
   *  filter differently. A chip always names exactly one facet, so the query is never
   *  empty and needs no fallback to the bare feed.
   *
   *  Rendered as a real `<a href>` rather than a click handler: these are the
   *  homepage's only outgoing links into the catalogue, so they are what a crawler
   *  follows to reach the feed at all. */
  function planHref(plan: ApplyPlan): string {
    return `${resolve('/jobs')}?${browseQuery(plan)}`;
  }

  function feedHref(param: string, value: string): string {
    return planHref({ facets: [[param, value]] });
  }

  /** What, rather than where: the starting points in the curated group order the filter
   *  modal uses — Engineering first, the consumer industries last. Built by the same
   *  function the dropdown's empty state uses, from the same distribution, and turned
   *  into a link by the same `planForSuggestion` the dropdown applies — so which facet
   *  a craft means is answered in one place, not two. */
  const crafts = $derived<Chip[]>(
    starterSuggestions(counts, CHIP_LIMIT).map((s) => ({
      href: planHref(planForSuggestion(s)),
      label: s.label,
      count: s.count,
    })),
  );

  /** Where, rather than what. Remote leads because it is the answer that is not a place;
   *  behind it the busiest countries the catalogue actually carries — measured, not
   *  listed, so this row cannot offer a country with nothing in it.
   *
   *  Unlike the crafts there is no curated order to honour: a country's only claim on
   *  the row is how much work is in it. */
  const places = $derived<Chip[]>([
    { href: feedHref('work_mode', 'remote'), label: 'Remote' },
    ...Object.entries(counts?.facets?.countries ?? {})
      .sort(([, a], [, b]) => b - a)
      .slice(0, COUNTRY_CHIP_LIMIT)
      .map(([code, count]) => ({
        href: feedHref('countries', code),
        label: countryLabel(code),
        count,
      })),
  ]);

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
    <p class="mt-2 text-sm text-muted-foreground">Explore junior, mid and senior roles across all locations.</p>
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

<section aria-labelledby="curriculum-heading" class="py-8 sm:py-10">
  <div class="mb-6">
    <h2 id="curriculum-heading" class="text-2xl font-semibold tracking-tight sm:text-3xl">Jobs by curriculum</h2>
    <p class="mt-2 text-sm text-muted-foreground">Explore open jobs matched to your course. Check each posting for experience and other requirements.</p>
  </div>
  {#if curriculum}
    {#if curriculum.updating}
      <p class="mb-4 text-sm text-muted-foreground">Matching is in progress. Counts show jobs processed so far.</p>
    {/if}
    <nav aria-label="Browse by curriculum" class="grid grid-cols-1 gap-3 sm:grid-cols-3">
      {#each curriculum.tracks as track (track.id)}
        <a href={resolve('/curriculum/[track]', { track: track.id })} class="group rounded-2xl border border-border bg-card p-5 transition-colors hover:border-brand hover:bg-brand-muted">
          <span class="flex items-center justify-between gap-3">
            <span class="text-base font-semibold">{track.label}</span>
            <ArrowRight class="size-4 shrink-0 text-muted-foreground transition-colors group-hover:text-brand-strong" />
          </span>
          <span class="mt-3 block text-3xl font-semibold tabular-nums tracking-tight">{track.count.toLocaleString('en-US')}</span>
          <span class="mt-1 block text-sm text-muted-foreground">matched jobs</span>
        </a>
      {:else}
        <p class="text-sm text-muted-foreground">No curriculum filters are available yet.</p>
      {/each}
    </nav>
  {:else}
    <p class="text-sm text-muted-foreground">Curriculum counts temporarily unavailable.</p>
  {/if}
</section>

{#if crafts.length > 0}
  <section aria-labelledby="browse-heading" class="py-8 sm:py-10">
    <div class="mb-6 flex flex-wrap items-end justify-between gap-3">
      <div>
        <p class="mb-2 text-xs font-medium uppercase tracking-widest text-brand-strong">A PLACE TO START</p>
        <h2 id="browse-heading" class="text-2xl font-semibold tracking-tight sm:text-3xl">Find your direction</h2>
        <p class="mt-2 text-sm text-muted-foreground">Explore the roles that fit what you love to do.</p>
      </div>
      <a href={resolve('/jobs')} class="inline-flex items-center gap-2 text-sm font-medium text-brand-strong hover:underline">
        View all jobs <ArrowRight class="size-4" />
      </a>
    </div>
    <nav aria-label="Browse by specialization" class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
      {#each crafts as craft (craft.href)}
        <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- planHref resolves /jobs and serializes the existing filter -->
        <a href={craft.href} class="group flex items-center gap-4 rounded-2xl border border-border bg-card p-5 transition-colors hover:border-brand hover:bg-brand-muted">
          <span class="flex size-11 shrink-0 items-center justify-center rounded-xl bg-brand-muted text-brand-strong">
            <BriefcaseBusiness class="size-5" />
          </span>
          <span class="min-w-0 flex-1">
            <span class="block text-base font-semibold">{craft.label}</span>
            {#if craft.count !== undefined}
              <span class="mt-1 block text-sm text-muted-foreground">{craft.count.toLocaleString('en-US')} jobs</span>
            {/if}
          </span>
          <ArrowRight class="size-4 shrink-0 text-muted-foreground transition-colors group-hover:text-brand-strong" />
        </a>
      {/each}
    </nav>
    {#if places.length > 1}
      <nav aria-label="Browse by location" class="mt-5 flex flex-wrap items-center gap-2">
        <span class="mr-1 text-xs text-muted-foreground">Looking elsewhere?</span>
        {#each places as place (place.href)}
          <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- feedHref resolves /jobs and serializes the existing location filter -->
          <a href={place.href} class="rounded-full border border-border px-3 py-2 text-xs text-muted-foreground transition-colors hover:border-brand hover:text-brand-strong">{place.label}</a>
        {/each}
      </nav>
    {/if}
  </section>
{/if}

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
      <p class="mt-2 text-sm text-muted-foreground">Tech and IT roles first within each experience level, plus sales and marketing. Intern and junior opportunities lead.</p>
    </div>
    <!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- query appended to the resolved jobs route -->
    <a href={`${resolve('/jobs')}?${HOME_JOBS_QUERY}`} class="inline-flex items-center gap-2 text-sm font-medium text-brand-strong hover:underline">
      View all jobs <ArrowRight class="size-4" />
    </a>
  </div>
  {#if recentJobs === null}
    <p class="rounded-2xl border border-border bg-card p-6 text-sm text-muted-foreground">Recent jobs are temporarily unavailable. View all jobs to try again.</p>
  {:else if recentJobs.length === 0}
    <p class="rounded-2xl border border-border bg-card p-6 text-sm text-muted-foreground">No jobs from reviewed Bangladeshi companies are available right now. Check back soon.</p>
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
