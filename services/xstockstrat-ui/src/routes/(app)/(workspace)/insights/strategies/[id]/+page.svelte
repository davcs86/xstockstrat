<script lang="ts">
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import {
    Alert,
    Badge,
    Button,
    Card,
    Field,
    Input,
    Page,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { useQueryClient } from '@tanstack/svelte-query';
  import {
    BacktestStatus,
    NoTradeReason,
    SizingMode,
  } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { FillMode } from '@xstockstrat/proto/ingest/v1/ingest_pb';
  import { APP_NAME } from '@/lib/app';
  import { gapToBackfillRequest } from '@/lib/backtestBackfill';
  import { FILL_MODEL_LABEL, SIZING_MODE_LABEL } from '@/lib/backtestLabels';
  import { useRunBacktest, useTriggerBackfill } from '@/lib/client/useBacktest';
  import { useIsAdmin } from '@/lib/client/useLiveStrategies';
  import { useStrategyAnalytics } from '@/lib/client/useOpportunities';
  import {
    useBacktestDetail,
    useBacktestHistory,
    useStrategyReport,
  } from '@/lib/client/useStrategies';
  import { useGetStrategy, useSetStrategyLiveInsights } from '@/lib/client/useStrategyDefinitions';
  import Breadcrumb from '@/lib/components/Breadcrumb.svelte';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import BacktestDiagnostics from '@/lib/components/insights/BacktestDiagnostics.svelte';
  import EquityCurveChart from '@/lib/components/insights/EquityCurveChart.svelte';
  import PortfolioEquityCurveChart from '@/lib/components/insights/PortfolioEquityCurveChart.svelte';
  import RuleSummary from '@/lib/components/insights/RuleSummary.svelte';
  import { errMessage } from '@/lib/errMessage';
  import { timestampToDate } from '@/lib/protoTime';
  import { formatSymbolYears, isNotFoundError } from '@/lib/scoreDisplay';

  // The analysis service caps a backtest at two calendar years.
  const MAX_RANGE_DAYS = 730;
  function shiftDay(iso: string, days: number): string {
    const ms = new Date(iso).getTime();
    if (Number.isNaN(ms)) return iso;
    return new Date(ms + days * 86_400_000).toISOString().slice(0, 10);
  }

  const id = $derived(page.params.id ?? '');
  const queryClient = useQueryClient();
  const report = useStrategyReport(() => id);
  const history = useBacktestHistory(() => id);
  const admin = useIsAdmin();
  const definitionQuery = useGetStrategy(() => id);
  const analyticsQuery = useStrategyAnalytics(() => id);
  const setLive = useSetStrategyLiveInsights();
  const run = useRunBacktest();
  const backfill = useTriggerBackfill();

  // The form is drawn on the server; a click before the page's scripts run would be lost.
  let ready = $state(false);
  onMount(() => {
    ready = true;
  });

  let symbol = $state('AAPL');
  let start = $state('2024-01-01');
  let end = $state('2024-12-31');
  let initialCapital = $state('100000');

  // An opened past run; its stored detail is drawn by the same parts as a fresh run.
  let selectedRunId = $state<string | undefined>();
  const detail = useBacktestDetail(() => selectedRunId);

  function runBacktest() {
    const stamp = (iso: string) => {
      const ms = new Date(iso).getTime();
      return { seconds: BigInt(Math.floor(ms / 1000)), nanos: (ms % 1000) * 1_000_000 };
    };
    run.mutate(
      {
        strategyId: id,
        // The registered definition runs, so the run earns evidence toward the grade.
        strategyIdRef: id,
        symbols: symbol ? [symbol] : [],
        initialCapital: parseFloat(initialCapital),
        range: { start: stamp(start), end: stamp(end) },
      },
      {
        // A fresh result must not stand behind an opened past run.
        onSuccess: () => {
          selectedRunId = undefined;
          void queryClient.invalidateQueries({ queryKey: ['analysis-report', id] });
          void queryClient.invalidateQueries({ queryKey: ['analysis-backtests', id] });
        },
      },
    );
  }

  // With a past run open only that run's detail shows: a run without stored detail never shows another's.
  const result = $derived(
    selectedRunId ? detail.query.data : (run.data ?? report.data?.latestBacktest),
  );
  const pastRuns = $derived(history.data?.runs ?? []);
  type Run = (typeof pastRuns)[number];
  const gradeCleared = $derived(
    isNotFoundError(report.error) || (!!report.data && !report.data.score),
  );
  const definition = $derived(definitionQuery.data);
  const analytics = $derived(analyticsQuery.data);
  const score = $derived(report.data?.score);
  const gap = $derived(
    result?.status === BacktestStatus.INSUFFICIENT_DATA ? result.coverageGaps[0] : undefined,
  );
  const lifecycle = $derived(
    !definition ? '' : !definition.active ? 'Off' : definition.liveEnabled ? 'Active' : 'Paused',
  );

  const isoDay = (date: Date | undefined) => date?.toISOString().slice(0, 10) ?? '';
  const when = (run: Run) => timestampToDate(run.completedAt)?.getTime() ?? 0;
  const columns: Column<Run>[] = [
    { key: 'when', header: 'When', sort: (a, b) => when(a) - when(b) },
    { key: 'symbols', header: 'Symbols', value: (run) => run.symbols.join(', ') || '—' },
    { key: 'mode', header: 'Mode', value: (run) => SIZING_MODE_LABEL[run.sizingMode] },
    { key: 'fillModel', header: 'Fill model', value: (run) => FILL_MODEL_LABEL[run.fillModel] },
    {
      key: 'range',
      header: 'Range',
      value: (run) =>
        run.rangeStart && run.rangeEnd
          ? `${isoDay(timestampToDate(run.rangeStart))}–${isoDay(timestampToDate(run.rangeEnd))}`
          : '—',
    },
    {
      key: 'return',
      header: 'Return',
      numeric: true,
      sort: (a, b) => (a.totalReturn ?? 0) - (b.totalReturn ?? 0),
    },
    {
      key: 'sharpe',
      header: 'Sharpe',
      numeric: true,
      value: (run) => (run.sharpeRatio ?? 0).toFixed(2),
      sort: (a, b) => (a.sharpeRatio ?? 0) - (b.sharpeRatio ?? 0),
    },
    {
      key: 'trades',
      header: 'Trades',
      numeric: true,
      value: (run) => String(run.totalTrades ?? 0),
      sort: (a, b) => (a.totalTrades ?? 0) - (b.totalTrades ?? 0),
    },
    { key: 'runScore', header: 'Run score', numeric: true },
  ];

  const metrics = $derived(
    !result
      ? []
      : ([
          [
            'Total Return',
            `${((result.totalReturn ?? 0) * 100).toFixed(2)}%`,
            (result.totalReturn ?? 0) >= 0,
          ],
          ['Sharpe Ratio', (result.sharpeRatio ?? 0).toFixed(3), (result.sharpeRatio ?? 0) >= 1],
          ['Max Drawdown', `${((result.maxDrawdown ?? 0) * 100).toFixed(2)}%`, undefined],
          [
            'Win Rate',
            `${((result.winRate ?? 0) * 100).toFixed(1)}%`,
            (result.winRate ?? 0) >= 0.5,
          ],
          ['Total Trades', String(result.totalTrades ?? 0), undefined],
          ['Profit Factor', (result.profitFactor ?? 0).toFixed(2), (result.profitFactor ?? 0) >= 1],
        ] as [string, string, boolean | undefined][]),
  );
  const muted = 'text-(length:--font-size-secondary) text-muted-foreground';
  const meta = 'text-(length:--font-size-meta) text-muted-foreground';
</script>

<svelte:head><title>{id} · {APP_NAME}</title></svelte:head>

{#snippet notice(text: string, testId?: string)}
  <Card.Root class="col-span-full">
    <Card.Content><p data-testid={testId} class={muted}>{text}</p></Card.Content>
  </Card.Root>
{/snippet}

{#snippet warnings(list: string[], testId: string)}
  <Card.Root data-testid={testId}>
    <Card.Header><Card.Title level={2}>Warnings</Card.Title></Card.Header>
    <Card.Content>
      <ul class="list-disc pl-5 text-(length:--font-size-secondary) text-warning">
        {#each list as warning, i (i)}<li>{warning}</li>{/each}
      </ul>
    </Card.Content>
  </Card.Root>
{/snippet}

<Page.Root width="fluid">
  <Breadcrumb
    label="Strategy path"
    items={[{ label: 'Strategies', href: '/insights/strategies' }, { label: id }]}
  />
  <PageHeader title={id}>
    {#snippet actions()}
      {#if definition?.origin?.updateAvailable}
        <Badge class="tone-info">Update available</Badge>
      {/if}
    {/snippet}
  </PageHeader>

  <Page.Grid>
    <!-- The grade is the strategy's, from evidence across symbols; a run's own score is in Past Runs. -->
    {#if score}
      <Card.Root>
        <Card.Header><Card.Title level={2}>Strategy Grade</Card.Title></Card.Header>
        <Card.Content class="flex flex-col gap-2">
          <p class="flex flex-wrap items-center gap-3">
            <span class="text-4xl font-bold text-buy">{score.rating}</span>
            <span class="text-2xl text-muted-foreground tabular-nums">
              {(score.overallScore * 100).toFixed(0)}%
            </span>
            {#if score.provisional}<Badge>Provisional</Badge>{/if}
          </p>
          <p class={meta}>
            Derived from {score.evidenceSymbols} symbols · {formatSymbolYears(score.evidenceDays)} — individual
            runs are graded separately
          </p>
          <dl class="flex flex-col gap-1.5 text-(length:--font-size-meta)">
            {#each Object.entries(score.componentScores ?? {}) as [key, value] (key)}
              <div class="flex justify-between gap-3">
                <dt class="text-muted-foreground capitalize">{key}</dt>
                <dd class="tabular-nums">{(value * 100).toFixed(0)}</dd>
              </div>
            {/each}
          </dl>
        </Card.Content>
      </Card.Root>
    {:else if gradeCleared}
      <Card.Root>
        <Card.Header><Card.Title level={2}>Strategy Grade</Card.Title></Card.Header>
        <Card.Content>
          <p class={muted}>Not scored yet — run a backtest to earn evidence.</p>
        </Card.Content>
      </Card.Root>
    {/if}

    {#if definition && definition.warnings.length > 0}
      {@render warnings(definition.warnings, 'strategy-warnings')}
    {/if}

    {#if definition}
      <Card.Root>
        <Card.Header><Card.Title level={2}>Live Evaluation</Card.Title></Card.Header>
        <Card.Content class="flex flex-col gap-3">
          <div class="flex items-center justify-between gap-2">
            <span
              class="text-(length:--font-size-secondary) font-semibold {definition.liveEnabled
                ? 'text-buy'
                : 'text-muted-foreground'}"
            >
              {definition.liveEnabled ? 'On' : 'Off'}
            </span>
            {#if admin.data}
              <Button
                variant={definition.liveEnabled ? 'outline' : 'default'}
                disabled={setLive.isPending}
                onclick={() =>
                  setLive.mutate({ strategyId: id, liveEnabled: !definition.liveEnabled })}
              >
                {definition.liveEnabled ? 'Disable' : 'Enable'}
              </Button>
            {/if}
          </div>
          {#if setLive.isError}
            <Alert.Root variant="destructive">
              <Alert.Description>
                Could not update live status — admin scope required.
              </Alert.Description>
            </Alert.Root>
          {/if}
          <div class="flex items-center justify-between gap-2 border-t pt-3">
            <div class="min-w-0">
              <p class="text-(length:--font-size-secondary) font-semibold">Signal-eligible</p>
              <p class={meta}>Joins platform-wide signals in the live universe.</p>
            </div>
            <Badge
              class={definition.signalEligible ? 'tone-buy' : undefined}
              data-testid="signal-eligible-badge"
            >
              {definition.signalEligible ? 'On' : 'Off'}
            </Badge>
          </div>
        </Card.Content>
      </Card.Root>

      <Card.Root>
        <Card.Header class="flex flex-row flex-wrap items-center justify-between gap-2">
          <Card.Title level={2}>Analytics</Card.Title>
          <Badge
            class={lifecycle === 'Active'
              ? 'tone-buy'
              : lifecycle === 'Paused'
                ? 'tone-paper'
                : undefined}
          >
            {lifecycle}
          </Badge>
        </Card.Header>
        <Card.Content>
          <dl class="grid grid-cols-2 gap-3 sm:grid-cols-3" data-testid="strategy-analytics">
            {#each [['Expectancy', analytics ? analytics.expectancy.toFixed(2) : '—'], ['Hit rate', analytics ? `${(analytics.blendedHitRate * 100).toFixed(0)}%` : '—'], ['Max drawdown', analytics ? `${(analytics.maxDrawdown * 100).toFixed(0)}%` : '—'], ['Signals 30d', analytics ? String(analytics.signals30d) : '—'], ['Taken', analytics ? String(analytics.taken) : '—']] as [label, value] (label)}
              <div class="rounded-(--radius-card-item) border p-3">
                <dt class={meta}>{label}</dt>
                <dd class="mt-1 font-mono text-lg font-semibold tabular-nums">{value}</dd>
              </div>
            {/each}
          </dl>
        </Card.Content>
      </Card.Root>

      <Card.Root data-testid="strategy-definition">
        <Card.Header><Card.Title level={2}>Definition</Card.Title></Card.Header>
        <Card.Content class="flex flex-col gap-3 text-(length:--font-size-secondary)">
          <div>
            <span class="text-muted-foreground">Components:</span>
            {definition.components.length}
            <ul class="mt-1 ml-4 list-disc {meta}">
              {#each definition.components as c, i (i)}
                {@const params = Object.entries(c.params ?? {})
                  .map(([k, v]) => `${k}=${v}`)
                  .join(', ')}
                <li>
                  <span class="text-foreground">{c.refName || '(unnamed)'}</span> —
                  {c.formulaId || c.indicator || '(none)'}{params
                    ? ` (${params})`
                    : ''}{c.sourceSymbol ? ` on ${c.sourceSymbol}` : ''}
                </li>
              {/each}
            </ul>
          </div>
          <RuleSummary label="Entry rule" value={definition.entryRule} />
          <RuleSummary label="Exit rule" value={definition.exitRule} />
          <p class={meta}>
            Re-entry cooldown: {definition.cooldownDays}d · Min hold: {definition.exitCooldownDays}d
          </p>
          {#if definition.deniedSymbols.length > 0}
            <p class={meta}>Denied: {definition.deniedSymbols.join(', ')}</p>
          {/if}
        </Card.Content>
      </Card.Root>
    {/if}

    <Card.Root>
      <Card.Header><Card.Title level={2}>Run Backtest</Card.Title></Card.Header>
      <Card.Content class="flex flex-col gap-3">
        <Field label="Symbol">
          {#snippet children(control)}
            <Input {...control} autocomplete="off" placeholder="AAPL" bind:value={symbol} />
          {/snippet}
        </Field>
        <Field label="Start Date">
          {#snippet children(control)}
            <Input
              {...control}
              type="date"
              max={end}
              min={shiftDay(end, -MAX_RANGE_DAYS)}
              bind:value={start}
            />
          {/snippet}
        </Field>
        <Field label="End Date" hint="Max range 2 years.">
          {#snippet children(control)}
            <Input
              {...control}
              type="date"
              min={start}
              max={shiftDay(start, MAX_RANGE_DAYS)}
              bind:value={end}
            />
          {/snippet}
        </Field>
        <Field label="Initial Capital ($)">
          {#snippet children(control)}
            <Input
              {...control}
              inputmode="decimal"
              autocomplete="off"
              bind:value={initialCapital}
            />
          {/snippet}
        </Field>
        <Button disabled={!ready || run.isPending} aria-busy={run.isPending} onclick={runBacktest}>
          Run Backtest
        </Button>
        {#if run.error}
          <Alert.Root variant="destructive">
            <Alert.Description>{errMessage(run.error)}</Alert.Description>
          </Alert.Root>
        {/if}
      </Card.Content>
    </Card.Root>

    {#if selectedRunId && detail.isNotFound}
      {@render notice(
        'No detailed data for this run — it predates detail persistence or its detail was evicted. Summary metrics remain in the Past Runs table below.',
        'run-detail-empty',
      )}
    {/if}
    {#if selectedRunId && detail.query.isLoading}
      {@render notice('Loading run detail…')}
    {/if}
    {#if result && result.warnings.length > 0}
      {@render warnings(result.warnings, 'backtest-warnings')}
    {/if}
    {#if result && gap}
      <Card.Root data-testid="insufficient-data">
        <Card.Header>
          <Card.Title level={2}>Insufficient data for this backtest</Card.Title>
        </Card.Header>
        <Card.Content class="flex flex-col items-start gap-3">
          <p class={muted}>
            {gap.symbol} has {String(gap.barsHave)} bars stored, but this backtest needs at least
            {String(gap.barsNeed)}. Backfill the missing range to run it.
          </p>
          <Button
            data-testid="backfill-action"
            disabled={backfill.isPending}
            aria-busy={backfill.isPending}
            onclick={() =>
              backfill.mutate(
                gapToBackfillRequest(
                  gap,
                  admin.data ? undefined : { fillMode: FillMode.GAPS_ONLY },
                ),
              )}
          >
            Backfill this range
          </Button>
          {#if backfill.data}
            <p
              data-testid="backfill-confirmation"
              class="text-(length:--font-size-secondary) text-buy"
            >
              Backfill started — job {backfill.data.jobId}
            </p>
          {/if}
          {#if backfill.error}
            <Alert.Root variant="destructive">
              <Alert.Description>
                Could not start backfill: {backfill.error.message}
              </Alert.Description>
            </Alert.Root>
          {/if}
        </Card.Content>
      </Card.Root>
    {/if}

    <!-- A run that only refused its symbols has no coverage gap; its reason still shows. -->
    {#if result && result.status === BacktestStatus.INSUFFICIENT_DATA && result.diagnostics.some((d) => d.noTradeReason !== NoTradeReason.UNSPECIFIED)}
      <BacktestDiagnostics diagnostics={result.diagnostics} />
    {/if}

    {#if result && result.status !== BacktestStatus.INSUFFICIENT_DATA}
      <Card.Root class="col-span-full">
        <Card.Header class="flex flex-row flex-wrap items-center gap-2">
          <Card.Title level={2}>Backtest Results</Card.Title>
          <!-- The mode and the fill model are named, so no run is read against one of another kind. -->
          <Badge data-testid="sizing-mode-badge">{SIZING_MODE_LABEL[result.sizingMode]}</Badge>
          <Badge data-testid="fill-model-badge">{FILL_MODEL_LABEL[result.fillModel]}</Badge>
        </Card.Header>
        <Card.Content>
          <dl class="grid grid-cols-2 gap-3 sm:grid-cols-3">
            {#each metrics as [label, value, positive] (label)}
              <div class="rounded-(--radius-card-item) bg-muted p-3">
                <dt class={meta}>{label}</dt>
                <dd
                  class="text-lg font-bold tabular-nums {positive === true
                    ? 'text-buy'
                    : positive === false
                      ? 'text-destructive'
                      : ''}"
                >
                  {value}
                </dd>
              </div>
            {/each}
          </dl>
        </Card.Content>
      </Card.Root>
      <EquityCurveChart diagnostics={result.diagnostics} trades={result.trades} />
      {#if result.sizingMode === SizingMode.PORTFOLIO && result.portfolioEquityCurve.length > 0}
        <PortfolioEquityCurveChart curve={result.portfolioEquityCurve} />
      {/if}
      <BacktestDiagnostics diagnostics={result.diagnostics} />
    {/if}

    {#if pastRuns.length > 0}
      <Card.Root class="col-span-full" data-testid="past-runs">
        <Card.Header><Card.Title level={2}>Past Runs</Card.Title></Card.Header>
        <Card.Content>
          <DataTable
            label="Past runs"
            {columns}
            rows={pastRuns}
            key={(run) => run.backtestId}
            rowAttrs={(run) => ({
              'data-testid': 'past-run-row',
              'aria-selected': selectedRunId === run.backtestId,
              class: selectedRunId === run.backtestId ? 'bg-muted' : undefined,
            })}
          >
            {#snippet cell(run, column)}
              {#if column.key === 'when'}
                <button
                  type="button"
                  class="inline-flex min-h-11 min-w-11 items-center text-left font-semibold text-primary-ink hover:underline"
                  aria-pressed={selectedRunId === run.backtestId}
                  onclick={() => (selectedRunId = run.backtestId)}
                >
                  <span class="sr-only">Show the run of </span>
                  {timestampToDate(run.completedAt)?.toLocaleString() ?? '—'}
                </button>
              {:else if column.key === 'return'}
                <span class={(run.totalReturn ?? 0) >= 0 ? 'text-buy' : 'text-destructive'}>
                  {((run.totalReturn ?? 0) * 100).toFixed(2)}%
                </span>
              {:else if column.key === 'runScore'}
                {#if run.rating}
                  <span class="font-semibold text-buy">{run.rating}</span>
                {:else}
                  —
                {/if}
              {:else}
                {column.value?.(run)}
              {/if}
            {/snippet}
          </DataTable>
        </Card.Content>
      </Card.Root>
    {/if}

    {#if report.isLoading && !result}
      {@render notice('Loading report…')}
    {/if}
    {#if !report.isLoading && !result && pastRuns.length === 0}
      {@render notice('No backtest results yet. Run a backtest using the form on the left.')}
    {/if}
  </Page.Grid>
</Page.Root>
