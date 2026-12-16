<script lang="ts">
  import { resolve } from '$app/paths';
  import { reopen } from '#lib/consent.svelte.js';

  const year = new Date().getFullYear();
  let { compact = false }: { compact?: boolean } = $props();
</script>

<footer class="border-t border-border">
  <div class="mx-auto flex max-w-6xl flex-col gap-4 px-4 py-6 text-xs text-muted-foreground sm:flex-row sm:items-center sm:justify-between">
    <p>© {year} PH Jobs <span class="mx-2" aria-hidden="true">·</span> Programming Hero</p>
    <nav aria-label="Footer" class="flex flex-wrap items-center gap-x-5 gap-y-3">
      {#if !compact}
        <a href={resolve('/privacy')} class="transition-colors hover:text-foreground">Privacy</a>
        <a href={resolve('/terms')} class="transition-colors hover:text-foreground">Terms</a>
      {/if}
      <button type="button" onclick={reopen} class="transition-colors hover:text-foreground">Cookie settings</button>
    </nav>
  </div>
</footer>
