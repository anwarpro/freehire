<script lang="ts">
  import { Button } from '#lib/ui/index.js';
  import { filtersToParams, type JobFilters } from '#lib/facetModel.js';
  import { remoteJobFilters, selectedRemoteJobScope, type RemoteJobScope } from '#lib/remoteJobs.js';

  let { filters, onApply }: { filters: JobFilters; onApply: (query: string) => void } = $props();
  const selected = $derived(selectedRemoteJobScope(filters));
  function toggle(scope: RemoteJobScope) {
    onApply(filtersToParams(remoteJobFilters(filters, selected === scope ? null : scope)).toString());
  }
</script>

<div class="flex flex-wrap gap-2" role="group" aria-label="Remote job eligibility">
  <Button type="button" size="sm" variant={selected === 'anywhere' ? 'primary' : 'outline'}
    aria-pressed={selected === 'anywhere'} onclick={() => toggle('anywhere')}
    title="Remote jobs explicitly open worldwide">Work From Anywhere (WFA)</Button>
  <Button type="button" size="sm" variant={selected === 'regional' ? 'primary' : 'outline'}
    aria-pressed={selected === 'regional'} onclick={() => toggle('regional')}
    title="Remote jobs restricted to known regions; check the posting for eligible locations">Regional Remote</Button>
</div>
