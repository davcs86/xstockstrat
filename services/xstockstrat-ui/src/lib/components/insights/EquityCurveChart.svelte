<script lang="ts">
  import {
    Card,
    Chart,
    Collapsible,
    Table,
    type ChartMarker,
    type ChartSeries,
  } from '@hom3lab/tenant-kit-ui';
  import type { SymbolDiagnostics, TradeRecord } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import {
    buildEquitySeries,
    buildTradeMarkers,
    hasEquityData,
    tradeMarkerLabel,
  } from '@/lib/equityCurve';
  import { SERIES_PALETTE } from '@/lib/seriesPalette';

  // A run's equity over time, one line per symbol: dollars for one symbol, % return from each line's first
  // bar for several. The fresh run and an opened past run draw the same component.
  let {
    diagnostics,
    trades,
  }: { diagnostics: SymbolDiagnostics[] | undefined; trades: TradeRecord[] | undefined } = $props();

  const curve = $derived(buildEquitySeries(diagnostics));
  const markers = $derived(buildTradeMarkers(trades, curve.series));
  const day = (ms: number) => new Date(ms).toISOString().slice(0, 10);
  const money = (value: number) => `$${Math.round(value).toLocaleString()}`;
  const read = $derived(
    curve.mode === 'absolute' ? money : (value: number) => `${value.toFixed(2)}%`,
  );

  const series = $derived<ChartSeries[]>(
    curve.series.map((s, i) => ({
      type: 'line',
      name: s.symbol,
      color: SERIES_PALETTE[i % SERIES_PALETTE.length].token,
      data: s.points.map((p) => ({ time: Math.floor(p.t / 1000), value: p.value })),
    })),
  );
  const lines = $derived<ChartMarker[]>(
    markers.map((m) => ({
      time: Math.floor(m.t / 1000),
      label: tradeMarkerLabel(m),
      color: m.kind === 'entry' ? '--buy' : '--sell',
    })),
  );
  const summary = $derived.by(() => {
    const parts = curve.series.map((s) => {
      const first = s.points[0];
      const last = s.points[s.points.length - 1];
      return `${s.symbol} from ${read(first.value)} on ${day(first.t)} to ${read(last.value)} on ${day(last.t)}`;
    });
    return `${curve.mode === 'absolute' ? 'Equity' : 'Return since the first bar'}: ${parts.join('; ')}.`;
  });
</script>

<Card.Root class="col-span-full">
  <Card.Header>
    <Card.Title level={2}>
      Equity Curve{curve.mode === 'normalized' ? ' — % return per symbol' : ''}
    </Card.Title>
  </Card.Header>
  <Card.Content class="flex flex-col gap-3">
    {#if !hasEquityData(diagnostics)}
      <p
        data-testid="equity-curve-empty"
        class="text-(length:--font-size-secondary) text-muted-foreground"
      >
        No equity curve data for this run.
      </p>
    {:else}
      <div data-testid="equity-curve-chart">
        <Chart
          label="Equity curve"
          {summary}
          panes={[{ series }]}
          markers={lines}
          format={read}
          source="This run's per-bar diagnostics."
        />
      </div>
      {#if markers.length > 0}
        <Collapsible.Root row open>
          <Collapsible.Trigger>Trades on the curve ({markers.length})</Collapsible.Trigger>
          <Collapsible.Content>
            <Table.Root label="Trades on the curve">
              <Table.Header>
                <Table.Row>
                  <Table.Head>No.</Table.Head>
                  <Table.Head>Trade</Table.Head>
                  <Table.Head>Date</Table.Head>
                  <Table.Head class="text-right">Curve</Table.Head>
                  <Table.Head class="text-right">Qty</Table.Head>
                  <Table.Head class="text-right">Entry</Table.Head>
                  <Table.Head class="text-right">Exit</Table.Head>
                  <Table.Head class="text-right">P&L</Table.Head>
                </Table.Row>
              </Table.Header>
              <Table.Body>
                {#each markers as marker, i (i)}
                  <Table.Row data-testid="trade-marker" data-kind={marker.kind}>
                    <Table.Cell class="tabular-nums">{i + 1}</Table.Cell>
                    <Table.Head scope="row">
                      {marker.kind === 'entry' ? 'Entry' : 'Exit'} — {marker.symbol} ({marker.side})
                    </Table.Head>
                    <Table.Cell>{day(marker.t)}</Table.Cell>
                    <Table.Cell class="text-right tabular-nums">{read(marker.value)}</Table.Cell>
                    <Table.Cell class="text-right tabular-nums">{marker.qty.toFixed(2)}</Table.Cell>
                    <Table.Cell class="text-right tabular-nums">
                      ${marker.entryPrice.toFixed(2)}
                    </Table.Cell>
                    <Table.Cell class="text-right tabular-nums">
                      ${marker.exitPrice.toFixed(2)}
                    </Table.Cell>
                    <Table.Cell
                      class="text-right tabular-nums {marker.pnl >= 0
                        ? 'text-buy'
                        : 'text-destructive'}"
                    >
                      ${marker.pnl.toFixed(2)}
                    </Table.Cell>
                  </Table.Row>
                {/each}
              </Table.Body>
            </Table.Root>
          </Collapsible.Content>
        </Collapsible.Root>
      {/if}
    {/if}
  </Card.Content>
</Card.Root>
