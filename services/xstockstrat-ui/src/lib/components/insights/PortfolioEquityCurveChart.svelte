<script lang="ts">
  import { Card, Chart } from '@hom3lab/tenant-kit-ui';
  import type { EquityPoint } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { timestampToMillis } from '@/lib/protoTime';
  import { SERIES_PALETTE } from '@/lib/seriesPalette';

  // A portfolio-mode run's one shared-pool line (cash and every position marked to market), in dollars: the
  // run's aggregate curve, beside the per-symbol one.
  let { curve }: { curve: EquityPoint[] | undefined } = $props();

  const points = $derived(
    (curve ?? [])
      .map((p) => ({ t: timestampToMillis(p.timestamp) ?? 0, value: p.equity }))
      .filter((p) => p.t > 0)
      .sort((a, b) => a.t - b.t),
  );
  const day = (ms: number) => new Date(ms).toISOString().slice(0, 10);
  const money = (value: number) => `$${Math.round(value).toLocaleString()}`;
</script>

<Card.Root class="col-span-full">
  <Card.Header><Card.Title level={2}>Portfolio Equity Curve</Card.Title></Card.Header>
  <Card.Content>
    {#if points.length === 0}
      <p
        data-testid="portfolio-equity-empty"
        class="text-(length:--font-size-secondary) text-muted-foreground"
      >
        No portfolio equity curve data for this run.
      </p>
    {:else}
      {@const first = points[0]}
      {@const last = points[points.length - 1]}
      <div data-testid="portfolio-equity-curve-chart">
        <Chart
          label="Portfolio equity curve"
          summary="Portfolio equity from {money(first.value)} on {day(first.t)} to {money(
            last.value,
          )} on {day(last.t)}."
          panes={[
            {
              series: [
                {
                  type: 'line',
                  name: 'Portfolio',
                  color: SERIES_PALETTE[0].token,
                  data: points.map((p) => ({ time: Math.floor(p.t / 1000), value: p.value })),
                },
              ],
            },
          ]}
          format={money}
          source="This run’s shared-pool equity."
        />
      </div>
    {/if}
  </Card.Content>
</Card.Root>
