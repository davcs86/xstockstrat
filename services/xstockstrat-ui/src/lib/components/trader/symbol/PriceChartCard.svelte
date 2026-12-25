<script lang="ts">
  import { Alert, Card, Chart, type ChartLine, type ChartPane } from '@hom3lab/tenant-kit-ui';
  import type { ComponentSeries } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import type { Bar } from '@xstockstrat/proto/marketdata/v1/marketdata_pb';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import { mapBars } from '@/lib/chart';
  import {
    CHART_WINDOW_BARS,
    isChartable,
    seriesSlots,
    toLineData,
    type ProtoTime,
    type WindowedIndicatorSeries,
  } from '@/lib/indicatorChart';
  import { fmtUsd } from '@/lib/money';

  // The symbol's candles and, under them, one pane per chartable indicator, on one time scale. Drawn for any
  // symbol, held or not: the levels come as numbers, never from a position object.
  let {
    symbol,
    bars,
    readAt,
    pending,
    error,
    indicators,
    avg,
    stop,
    last,
    target,
    signalStop,
  }: {
    symbol: string;
    /** Every fetched bar; only the tail of `CHART_WINDOW_BARS` is drawn. */
    bars: Bar[];
    /** When the bars were read, ms. */
    readAt: number;
    pending: boolean;
    error: string | null;
    indicators: WindowedIndicatorSeries<ProtoTime, ComponentSeries> | undefined;
    avg: number;
    stop: number;
    last: number;
    /** The signal's own levels; absent means no line, never one at 0. */
    target: number | undefined;
    signalStop: number | undefined;
  } = $props();

  const candles = $derived(mapBars(bars).slice(-CHART_WINDOW_BARS));
  const charted = $derived(
    (indicators?.components ?? []).filter((c) => isChartable(c, indicators?.insufficient)),
  );
  const panes = $derived.by((): ChartPane[] => {
    const slots = indicators ? seriesSlots(indicators.components, indicators.insufficient) : [];
    return [
      { series: [{ type: 'candles', name: 'price', up: '--buy', down: '--sell', data: candles }] },
      ...(indicators?.components ?? []).flatMap((component, c): ChartPane[] =>
        isChartable(component, indicators?.insufficient)
          ? [
              {
                name: component.refName,
                // `refName.series`: two indicators that both emit "value" must not share a name.
                series: component.series.map((series, s) => ({
                  type: 'line',
                  name: `${component.refName}.${series.name}`,
                  color: slots[c][s].token,
                  data: toLineData(series.values, indicators?.times ?? []),
                })),
              },
            ]
          : [],
      ),
    ];
  });
  const lines = $derived<ChartLine[]>([
    ...(avg > 0 ? [{ label: 'avg cost', value: avg }] : []),
    ...(stop > 0 ? [{ label: 'stop', value: stop, color: '--sell' }] : []),
    ...(target !== undefined ? [{ label: 'target', value: target, color: '--buy' }] : []),
    ...(signalStop !== undefined
      ? [{ label: 'signal stop', value: signalStop, color: '--sell' }]
      : []),
  ]);
  const summary = $derived(
    `${symbol}, ${candles.length} daily bars: the last close is ${fmtUsd(candles.at(-1)?.close)}.` +
      (charted.length > 0
        ? ` Under the price, in order: ${charted.map((c) => c.refName).join(', ')}.`
        : ''),
  );
  const vendor = $derived(bars.at(-1)?.source);
  const caption = $derived(
    [
      avg > 0 ? `avg ${fmtUsd(avg)}` : '',
      stop > 0 ? `stop ${fmtUsd(stop)}` : '',
      last > 0 ? `last ${fmtUsd(last)}` : '',
    ].filter(Boolean),
  );
</script>

<Card.Root class="col-span-full">
  <Card.Header class="flex-row flex-wrap items-center justify-between gap-2">
    <Card.Title level={2}>Price · {symbol}</Card.Title>
    {#if caption.length > 0}
      <span class="text-(length:--font-size-meta) text-muted-foreground">
        {caption.join(' · ')}
      </span>
    {/if}
  </Card.Header>
  <Card.Content class="flex flex-col gap-3">
    {#if error}
      <Alert.Root variant="destructive">
        <Alert.Description>{error}</Alert.Description>
      </Alert.Root>
    {/if}
    {#if pending}
      <Skeleton class="h-65 w-full" />
    {:else if !error || bars.length > 0}
      <Chart
        label="Price of {symbol}"
        {summary}
        {panes}
        {lines}
        source="Daily bars{vendor ? ` from ${vendor}` : ''}, read {new Date(
          readAt,
        ).toLocaleString()}"
      />
    {/if}
    {#if lines.length > 0}
      <div
        class="flex flex-wrap gap-x-4 gap-y-1 font-mono text-(length:--font-size-meta) text-muted-foreground"
        data-testid="chart-legend"
      >
        {#if avg > 0}<span><span aria-hidden="true">— —</span> avg cost {fmtUsd(avg)}</span>{/if}
        {#if stop > 0}
          <span><span aria-hidden="true" class="text-sell">— —</span> stop {fmtUsd(stop)}</span>
        {/if}
        {#if target !== undefined}
          <span data-testid="legend-target">
            <span aria-hidden="true" class="text-buy">— —</span> target {fmtUsd(target)}
          </span>
        {/if}
        {#if signalStop !== undefined}
          <span data-testid="legend-signal-stop">
            <span aria-hidden="true" class="text-sell">— —</span> signal stop {fmtUsd(signalStop)}
          </span>
        {/if}
      </div>
    {/if}
  </Card.Content>
</Card.Root>
