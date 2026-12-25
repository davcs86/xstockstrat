<script lang="ts">
  import { Alert, Badge, Button, Card } from '@hom3lab/tenant-kit-ui';
  import { useQueryClient } from '@tanstack/svelte-query';
  import {
    BacktestStatus,
    type BacktestRunSummary,
  } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { FillMode } from '@xstockstrat/proto/ingest/v1/ingest_pb';
  import {
    backfillJobMessage,
    backfillSpanDays,
    gapKey,
    gapToBackfillRequest,
    noVendorDataMessage,
    triggerErrorMessage,
  } from '@/lib/backtestBackfill';
  import { useBackfillStatus, useTriggerBackfill } from '@/lib/client/useBackfills';
  import { useRunBacktest } from '@/lib/client/useBacktest';
  import { useBacktestHistory } from '@/lib/client/useStrategies';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import StrategyPicker from '@/lib/components/insights/StrategyPicker.svelte';
  import { errMessage } from '@/lib/errMessage';
  import { pnlClass } from '@/lib/money';
  import { timestampToDate } from '@/lib/protoTime';

  // The resolved strategy's stored runs that include this symbol, and a run of its own. A run's detail stays on
  // the strategy's page.
  let {
    symbol,
    strategyId,
    onStrategyChange,
  }: { symbol: string; strategyId: string; onStrategyChange: (id: string) => void } = $props();

  const queryClient = useQueryClient();
  const history = useBacktestHistory(() => strategyId || undefined);
  const run = useRunBacktest();
  const trigger = useTriggerBackfill();
  // Jobs have no owner: the panel follows only the job its own request started.
  let backfillJobId = $state<string>();
  let filledGapKey = $state<string>();
  const backfillJob = useBackfillStatus(() => backfillJobId);

  const runs = $derived((history.data?.runs ?? []).filter((r) => r.symbols.includes(symbol)));
  const gap = $derived(run.data?.coverageGaps[0]);
  const gapFilled = $derived(gap !== undefined && filledGapKey === gapKey(gap));
  const jobMessage = $derived(
    backfillJobId && backfillJob.data ? backfillJobMessage(backfillJob.data, symbol) : undefined,
  );
  const backfillBusy = $derived(
    trigger.isPending || (!!backfillJobId && (!jobMessage || jobMessage.state === 'running')),
  );

  const isoToTimestamp = (iso: string) => {
    const ms = new Date(iso).getTime();
    return { seconds: BigInt(Math.floor(ms / 1000)), nanos: (ms % 1000) * 1_000_000 };
  };

  // The window and capital of the strategy page's own runner.
  function runBacktest() {
    run.mutate(
      {
        strategyId,
        strategyIdRef: strategyId,
        symbols: [symbol],
        initialCapital: 100000,
        range: { start: isoToTimestamp('2024-01-01'), end: isoToTimestamp('2024-12-31') },
      },
      {
        onSuccess: () =>
          queryClient.invalidateQueries({ queryKey: ['analysis-backtests', strategyId] }),
      },
    );
  }

  function backfill() {
    if (!gap) return;
    trigger.mutate(
      gapToBackfillRequest(gap, {
        fillMode: FillMode.GAPS_ONLY,
        rangeEnd: gap.requestedRange?.end,
      }),
      { onSuccess: (res) => (backfillJobId = res.jobId) },
    );
  }

  function rerun() {
    if (gap) filledGapKey = gapKey(gap);
    backfillJobId = undefined;
    runBacktest();
  }

  const percent = (n: number | undefined) => `${((n ?? 0) * 100).toFixed(2)}%`;
  const columns: Column<BacktestRunSummary>[] = [
    {
      key: 'when',
      header: 'When',
      value: (r) => timestampToDate(r.completedAt)?.toLocaleDateString() ?? '—',
    },
    { key: 'status', header: 'Status' },
    { key: 'return', header: 'Return', numeric: true },
    {
      key: 'sharpe',
      header: 'Sharpe',
      numeric: true,
      value: (r) => (r.sharpeRatio ?? 0).toFixed(2),
    },
    { key: 'trades', header: 'Trades', numeric: true, value: (r) => String(r.totalTrades ?? 0) },
  ];
  const MUTED = 'text-(length:--font-size-secondary) text-muted-foreground';
  // At 200 % text a label wraps in its button.
  const WRAP = 'max-w-full text-center whitespace-normal';
</script>

<div class="flex flex-col gap-3">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <Card.Title level={3}>Backtests</Card.Title>
    {#if strategyId}
      <span class="font-mono text-(length:--font-size-meta) wrap-anywhere text-muted-foreground">
        {strategyId}
      </span>
    {/if}
    <StrategyPicker
      value={strategyId}
      onChange={onStrategyChange}
      ariaLabel="Strategy for Backtests"
    />
  </div>
  {#if !strategyId}
    <p class={MUTED}>
      No strategy resolves for {symbol} — pick a live strategy above, add it to a watchlist bound to a
      strategy, or place an order under one, to back-test it here.
    </p>
  {:else}
    <div class="flex flex-wrap items-center gap-3">
      <Button
        class={WRAP}
        data-testid="run-backtest"
        disabled={run.isPending}
        onclick={runBacktest}
      >
        {run.isPending ? 'Running…' : 'Run backtest'}
      </Button>
      <span class="text-(length:--font-size-meta) text-muted-foreground">
        {symbol} · 2024 · $100k — history covers this strategy's runs only.
      </span>
    </div>
    {#if run.error}
      <Alert.Root variant="destructive">
        <Alert.Description>{errMessage(run.error)}</Alert.Description>
      </Alert.Root>
    {/if}
    <!-- A symbol without data answers a successful run with INSUFFICIENT_DATA and its gaps, not an error. -->
    {#if run.data?.status === BacktestStatus.INSUFFICIENT_DATA}
      <div class="flex flex-wrap items-center gap-2 {MUTED}" data-testid="backtest-insufficient">
        <Badge class="tone-warning">Insufficient data</Badge>
        <span>
          No ingested history for {symbol} in this window{gap
            ? ` — has ${gap.barsHave}, needs ${gap.barsNeed} bars`
            : ''}.
        </span>
        {#if gap && gapFilled}
          <span data-testid="backtest-no-vendor-data">{noVendorDataMessage(gap)}</span>
        {/if}
        {#if gap && !gapFilled}
          <Button
            variant="outline"
            class={WRAP}
            data-testid="backtest-backfill-action"
            disabled={backfillBusy}
            onclick={backfill}
          >
            Backfill missing data
          </Button>
        {/if}
        {#if jobMessage}<span data-testid="backtest-backfill-status">{jobMessage.text}</span>{/if}
        {#if jobMessage?.state === 'ready'}
          <Button variant="outline" class={WRAP} data-testid="backtest-rerun" onclick={rerun}>
            Re-run backtest
          </Button>
        {/if}
        {#if trigger.error}
          <span class="font-semibold text-destructive" data-testid="backtest-backfill-error">
            {triggerErrorMessage(trigger.error, {
              symbol,
              spanDays: backfillSpanDays({ start: gap?.gap?.start, end: gap?.requestedRange?.end }),
            })}
          </span>
        {/if}
      </div>
    {/if}
    {#if run.data?.status === BacktestStatus.OK}
      <p class={MUTED} data-testid="backtest-ok">
        Run complete — {percent(run.data.totalReturn)} return over {run.data.totalTrades ?? 0}
        trade{(run.data.totalTrades ?? 0) === 1 ? '' : 's'}.
      </p>
    {/if}
    {#if history.isPending}
      <p class={MUTED}>Loading backtest history…</p>
    {:else if runs.length === 0}
      <p class={MUTED} data-testid="no-backtests">
        No backtests including {symbol} under {strategyId} yet.
      </p>
    {:else}
      <div data-testid="backtests-table">
        <DataTable
          label="Backtests"
          {columns}
          rows={runs}
          key={(r) => r.backtestId}
          rowAttrs={() => ({ 'data-testid': 'backtest-row' })}
        >
          {#snippet cell(row, column)}
            {@const insufficient = row.status === BacktestStatus.INSUFFICIENT_DATA}
            {#if column.key === 'status'}
              {#if insufficient}<Badge class="tone-warning">No data</Badge>{:else}OK{/if}
            {:else if column.key === 'return'}
              <span
                class={[
                  'font-mono',
                  insufficient ? 'text-muted-foreground' : pnlClass(row.totalReturn ?? 0),
                ]}
              >
                {percent(row.totalReturn)}
              </span>
            {:else}
              {column.value?.(row)}
            {/if}
          {/snippet}
        </DataTable>
      </div>
    {/if}
  {/if}
</div>
