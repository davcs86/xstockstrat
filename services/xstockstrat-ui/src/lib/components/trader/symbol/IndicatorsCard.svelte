<script lang="ts">
  import { Card } from '@hom3lab/tenant-kit-ui';
  import type { ComponentSeries } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import StrategyPicker from '@/lib/components/insights/StrategyPicker.svelte';
  import type { ProtoTime, WindowedIndicatorSeries } from '@/lib/indicatorChart';

  // Which strategy's indicators the chart above draws, and what it could not draw: a component that failed and
  // one whose lookback is longer than the history say so here, never as a made-up line.
  let {
    symbol,
    strategyId,
    onStrategyChange,
    loading,
    indicators,
  }: {
    symbol: string;
    strategyId: string;
    onStrategyChange: (id: string) => void;
    loading: boolean;
    /** Absent while there is no strategy, or its strategy has no components. */
    indicators: WindowedIndicatorSeries<ProtoTime, ComponentSeries> | undefined;
  } = $props();

  const EYEBROW = 'text-(length:--font-size-meta-sm) font-semibold text-muted-foreground';
  const MUTED = 'text-(length:--font-size-secondary) text-muted-foreground';
</script>

<Card.Root class="col-span-full">
  <Card.Header class="flex-row flex-wrap items-center justify-between gap-2">
    <Card.Title level={2}>Indicators</Card.Title>
    <StrategyPicker
      value={strategyId}
      onChange={onStrategyChange}
      ariaLabel="Strategy for Indicators"
    />
  </Card.Header>
  <Card.Content>
    {#if loading}
      <div data-testid="indicator-panels-loading"><Skeleton class="h-40 w-full" /></div>
    {:else if !indicators}
      <p class={MUTED} data-testid="indicator-panels-empty">
        {strategyId
          ? 'This strategy has no components to chart.'
          : `No strategy resolves for ${symbol} to chart indicators.`}
      </p>
    {:else if indicators.components.length > 0}
      <ul class="flex flex-col gap-2" data-testid="indicator-panels">
        {#each indicators.components as component (component.refName)}
          {#if component.error}
            <li data-testid="indicator-panel-error">
              <span class={EYEBROW}>{component.refName}</span>
              <p class={MUTED}>Couldn’t compute this indicator — {component.error}</p>
            </li>
          {:else if indicators.insufficient.has(component.refName)}
            <li data-testid="indicator-panel-insufficient">
              <span class={EYEBROW}>{component.refName}</span>
              <p class={MUTED}>Not enough history</p>
            </li>
          {:else}
            <li
              class="flex flex-wrap items-baseline gap-x-3 gap-y-1"
              data-testid="indicator-panel"
              data-series-count={component.series.length}
              data-series={component.series.map((s) => s.name).join(',')}
            >
              <span class={EYEBROW}>{component.refName}</span>
              <span class="text-(length:--font-size-meta) text-muted-foreground">
                {component.series.map((s) => s.name).join(', ')}
              </span>
            </li>
          {/if}
        {/each}
      </ul>
    {/if}
  </Card.Content>
</Card.Root>
