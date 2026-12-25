<script lang="ts">
  import { useStrategyAnalytics } from '@/lib/client/useOpportunities';

  // One analytics figure of a strategy's row. Each cell asks for itself: the same key is one request.
  let {
    strategyId,
    field,
  }: {
    strategyId: string;
    field: 'signals30d' | 'taken' | 'hitRate' | 'expectancy' | 'maxDrawdown';
  } = $props();

  const query = useStrategyAnalytics(() => strategyId);
  const analytics = $derived(query.data);
</script>

{#if !analytics}
  —
{:else if field === 'signals30d'}
  {analytics.signals30d}
{:else if field === 'taken'}
  {analytics.taken}
{:else if field === 'hitRate'}
  {(analytics.blendedHitRate * 100).toFixed(0)}%
{:else if field === 'expectancy'}
  <span class={analytics.expectancy >= 0 ? 'text-buy' : 'text-destructive'}>
    {analytics.expectancy >= 0 ? '+' : ''}{analytics.expectancy.toFixed(2)}
  </span>
{:else}
  <span class="text-destructive">-{(analytics.maxDrawdown * 100).toFixed(0)}%</span>
{/if}
