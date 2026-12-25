<script lang="ts">
  import { summarizeRule } from '@/lib/ruleSummary';

  // An entry or exit rule in words, read-only: the wizard's Review step and the strategy page show the same.
  let { label, value }: { label: string; value: string } = $props();
  const summary = $derived(summarizeRule(value));
</script>

<div>
  <span class="text-muted-foreground">{label}:</span>
  {#if !summary || summary.parts.length === 0}
    <span class="text-muted-foreground">(none)</span>
  {:else}
    <div class="mt-1 rounded-(--radius-card-item) border p-2">
      <p class="text-(length:--font-size-meta) text-muted-foreground">
        Match {summary.op === 'AND' ? 'ALL' : 'ANY'} of:
      </p>
      <ul class="ml-4 list-disc">
        {#each summary.parts as part, i (i)}
          <li class="text-(length:--font-size-secondary)">{part}</li>
        {/each}
      </ul>
    </div>
  {/if}
</div>
