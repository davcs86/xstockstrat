<script lang="ts">
  import {
    Alert,
    Card,
    Chart,
    EmptyState,
    Field,
    Input,
    Page,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { createQuery } from '@tanstack/svelte-query';
  import { APP_NAME } from '@/lib/app';
  import { insightsConfigClient } from '@/lib/browserClients/insightsConfigClient';
  import { insightsLedgerClient } from '@/lib/browserClients/insightsLedgerClient';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import StatTile from '@/lib/components/StatTile.svelte';
  import TradingModeBadge from '@/lib/components/TradingModeBadge.svelte';
  import {
    buildEquityCurve,
    closedTradesFromEvents,
    dailyReturns,
    filterByWindow,
    maxDrawdown,
    readRiskFreeRate,
    readStartDateMs,
    rollingSharpe,
    summaryStats,
  } from '@/lib/performanceMetrics';
  import { SERIES_PALETTE } from '@/lib/seriesPalette';

  // Realized P&L of the closed positions: read from the ledger and the `ui/performance.*` config through the
  // insights BFF, every figure derived again at each poll.
  const POLL_INTERVAL_MS = 60_000;
  const MS_PER_DAY = 86_400_000;
  const SHARPE_LOOKBACK_DAYS = 30;

  const accounts = useAccountState();
  let startText = $state('');
  let endText = $state('');

  const events = createQuery(() => ({
    queryKey: ['insights-performance-events'],
    queryFn: async () =>
      (
        await insightsLedgerClient.queryEvents({
          eventType: 'portfolio.position.closed',
          page: { pageSize: 500, pageToken: '' },
        })
      ).events,
    refetchInterval: POLL_INTERVAL_MS,
  }));
  const config = createQuery(() => ({
    queryKey: ['insights-performance-config'],
    queryFn: async () => (await insightsConfigClient.getConfig({ namespace: 'ui' })).values,
    refetchInterval: POLL_INTERVAL_MS,
  }));

  const parseDate = (text: string) => {
    const ms = text ? Date.parse(text) : Number.NaN;
    return Number.isFinite(ms) ? ms : undefined;
  };
  const day = (ms: number) => new Date(ms).toISOString().slice(0, 10);
  const usd = (value: number) => `$${Math.round(value).toLocaleString()}`;

  const trades = $derived(closedTradesFromEvents(events.data ?? []));
  const metrics = $derived.by(() => {
    const values = config.data ?? {};
    const earliest = trades[0]?.occurredAtMs ?? Date.now();
    // The date fields override the configured base date; either end may be open.
    const startMs = parseDate(startText) ?? readStartDateMs(values, earliest);
    const endMs = parseDate(endText);
    const windowed = filterByWindow(trades, startMs, endMs);
    const curve = buildEquityCurve(windowed);
    // The Sharpe is over the last 30 calendar days of the chosen window.
    const anchor = endMs ?? windowed[windowed.length - 1]?.occurredAtMs ?? Date.now();
    const recent = filterByWindow(windowed, anchor - SHARPE_LOOKBACK_DAYS * MS_PER_DAY, endMs);
    return {
      curve,
      drawdown: maxDrawdown(curve),
      sharpe: rollingSharpe(dailyReturns(buildEquityCurve(recent)), readRiskFreeRate(values)),
      stats: summaryStats(windowed),
    };
  });

  const loading = $derived(events.isLoading || config.isLoading);
  const failed = $derived(events.error ?? config.error);
  const curve = $derived(metrics.curve);
  const stats = $derived(metrics.stats);
  const drawdown = $derived(metrics.drawdown);
</script>

<svelte:head><title>Performance · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid" data-testid="performance-page">
  <PageHeader
    title="Performance"
    description="Realized P&L across closed positions — cumulative equity, drawdown, rolling Sharpe, and per-trade averages."
  >
    {#snippet actions()}
      <div class="flex flex-wrap items-center gap-2">
        <TradingModeBadge mode={accounts.environmentMode} />
        {#if accounts.environmentMode === 'paper'}
          <span
            data-testid="paper-trading-label"
            class="text-(length:--font-size-meta) font-semibold text-paper"
          >
            Paper Trading
          </span>
        {/if}
      </div>
    {/snippet}
  </PageHeader>

  <div class="flex flex-wrap items-end gap-3">
    <Field label="From" id="perf-start">
      {#snippet children(control)}
        <Input {...control} type="date" data-testid="perf-start" bind:value={startText} />
      {/snippet}
    </Field>
    <Field label="To" id="perf-end">
      {#snippet children(control)}
        <Input {...control} type="date" data-testid="perf-end" bind:value={endText} />
      {/snippet}
    </Field>
  </div>

  {#if loading}
    <div data-testid="performance-loading"><Skeleton class="h-80 w-full" /></div>
  {:else if failed}
    <Alert.Root variant="destructive">
      <Alert.Description>Performance data is unavailable right now.</Alert.Description>
    </Alert.Root>
  {:else if curve.length === 0}
    <EmptyState
      title="No closed positions yet"
      description="Closed positions will appear here once trades are realized."
    />
  {:else}
    <Page.Grid>
      <Card.Root class="col-span-full">
        <Card.Content
          class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6"
          data-testid="performance-summary"
        >
          <StatTile label="Total trades" value={stats.totalTrades} />
          <StatTile label="Win rate" value="{(stats.winRate * 100).toFixed(1)}%" />
          <StatTile
            label="Total P&L"
            value={usd(stats.totalRealizedPnl)}
            tone={stats.totalRealizedPnl >= 0 ? 'gain' : 'loss'}
          />
          <StatTile
            label="Avg return / trade"
            value={stats.avgReturnPct === null ? '—' : `${(stats.avgReturnPct * 100).toFixed(2)}%`}
            tone={stats.avgReturnPct === null
              ? undefined
              : stats.avgReturnPct >= 0
                ? 'gain'
                : 'loss'}
          />
          <StatTile
            label="Avg hold (days)"
            value={stats.avgHoldTimeDays === null ? '—' : stats.avgHoldTimeDays.toFixed(1)}
          />
          <StatTile
            label="Max drawdown"
            value={drawdown ? usd(drawdown.dollars) : '—'}
            sub={drawdown ? `${(drawdown.pct * 100).toFixed(1)}%` : undefined}
            tone={drawdown && drawdown.dollars < 0 ? 'loss' : undefined}
          />
        </Card.Content>
      </Card.Root>

      <Card.Root class="col-span-full">
        <Card.Header><Card.Title level={2}>Cumulative realized P&L</Card.Title></Card.Header>
        <Card.Content>
          <div data-testid="equity-curve-chart">
            <Chart
              label="Cumulative realized P&L"
              summary="Cumulative realized P&L from {usd(curve[0].value)} on {day(
                curve[0].t,
              )} to {usd(curve[curve.length - 1].value)} on {day(
                curve[curve.length - 1].t,
              )}, over {stats.totalTrades} closed positions."
              panes={[
                {
                  series: [
                    {
                      type: 'line',
                      name: 'Cumulative P&L',
                      color: SERIES_PALETTE[0].token,
                      data: curve.map((p) => ({ time: Math.floor(p.t / 1000), value: p.value })),
                    },
                  ],
                },
              ]}
              format={usd}
              source="The ledger's closed positions, read again every minute."
              empty="One closed position is no curve yet; its figures are above."
            />
          </div>
        </Card.Content>
      </Card.Root>

      <Card.Root>
        <Card.Header><Card.Title level={2}>Rolling 30-day Sharpe</Card.Title></Card.Header>
        <Card.Content>
          {#if metrics.sharpe === null}
            <p
              data-testid="sharpe-na"
              class="text-(length:--font-size-secondary) text-muted-foreground"
            >
              Not available — not enough return variance in this window.
            </p>
          {:else}
            <p data-testid="sharpe-value" class="font-mono text-3xl font-semibold tabular-nums">
              {metrics.sharpe.toFixed(2)}
            </p>
          {/if}
        </Card.Content>
      </Card.Root>
    </Page.Grid>
  {/if}
</Page.Root>
