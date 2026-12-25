<script lang="ts">
  import { NativeSelect } from '@hom3lab/tenant-kit-ui';
  import { useStrategyDefinitions } from '@/lib/client/useStrategyDefinitions';

  // The strategy that drives a page's strategy-scoped panels: live strategies only. The page owns the value, so
  // every picker on it stays in step; `ariaLabel` MUST differ per picker on one page.
  let {
    value,
    onChange,
    ariaLabel,
  }: { value: string; onChange: (id: string) => void; ariaLabel: string } = $props();

  const defs = useStrategyDefinitions();
  const strategies = $derived((defs.data?.definitions ?? []).filter((s) => s.liveEnabled));
  // A strategy the address or a binding names stays shown although it is not live, so the select says the truth.
  const unlisted = $derived(value !== '' && !strategies.some((s) => s.strategyId === value));
</script>

<div class="w-full max-w-64">
  <NativeSelect
    aria-label={ariaLabel}
    {value}
    onchange={(event) => onChange(event.currentTarget.value)}
  >
    <option value="" disabled>Select a strategy…</option>
    {#if unlisted}<option {value}>{value}</option>{/if}
    {#each strategies as strategy (strategy.strategyId)}
      <option value={strategy.strategyId}>{strategy.displayName || strategy.strategyId}</option>
    {/each}
  </NativeSelect>
</div>
