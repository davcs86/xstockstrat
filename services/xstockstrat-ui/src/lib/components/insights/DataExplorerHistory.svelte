<script lang="ts">
  import { Alert, Button, Card, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import {
    FUNDAMENTAL_METRICS,
    downloadCsv,
    historicalToCsv,
    latestFiledMillis,
    metricValue,
    useHistoricalFundamentals,
    type MetricKey,
    type Period,
  } from '@/lib/client/useDataExplorer';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import { timestampToDate } from '@/lib/protoTime';
  import { fmtMetric, fmtRefreshed, needsUsdMark } from './dataExplorerFormat';
  import IndexChart from './IndexChart.svelte';

  // A symbol's fundamentals by fiscal period, as filed: one metric as a chart, every metric in a table with
  // each period's reporting currency and source, and the CSV of what is loaded.
  let { symbol, start, end }: { symbol: string; start?: Date; end?: Date } = $props();

  type PeriodType = 'all' | 'quarterly' | 'annual';
  let periodType = $state<PeriodType>('all');
  let metricKey = $state<MetricKey>('peRatio');

  const query = useHistoricalFundamentals(() => ({
    symbol,
    periodTypes: periodType === 'all' ? [] : [periodType],
    start,
    end,
  }));
  const periods = $derived<Period[]>(query.data?.pages.flatMap((p) => p.periods) ?? []);
  const selected = $derived(
    FUNDAMENTAL_METRICS.find((m) => m.key === metricKey) ?? FUNDAMENTAL_METRICS[1],
  );
  const day = (ts: Period['periodEnd']) => timestampToDate(ts)?.toISOString().slice(0, 10) ?? '—';

  const columns: Column<Period>[] = [
    { key: 'fiscalPeriod', header: 'Period' },
    { key: 'periodType', header: 'Type', value: (p) => p.periodType },
    { key: 'periodEnd', header: 'Period end', value: (p) => day(p.periodEnd) },
    { key: 'filedDate', header: 'Filed', value: (p) => day(p.filedDate) },
    { key: 'currency', header: 'Currency' },
    { key: 'source', header: 'Source' },
    ...FUNDAMENTAL_METRICS.map((m): Column<Period> => ({
      key: m.name,
      header: m.label,
      numeric: true,
    })),
  ];
  const place = $derived(new Map(periods.map((period, i) => [period, String(i)])));
  const muted = 'text-(length:--font-size-secondary) text-muted-foreground';
</script>

<Card.Root>
  <Card.Header class="flex flex-row flex-wrap items-center justify-between gap-2">
    <Card.Title level={2}>Historical</Card.Title>
    <span
      class="text-(length:--font-size-meta) text-muted-foreground"
      data-testid="de-hist-refreshed"
    >
      Last refreshed: {fmtRefreshed(latestFiledMillis(periods))}
    </span>
    <div class="flex flex-wrap items-center gap-2">
      <NativeSelect aria-label="Period type" bind:value={periodType}>
        <option value="all">All periods</option>
        <option value="quarterly">Quarterly</option>
        <option value="annual">Annual</option>
      </NativeSelect>
      <NativeSelect aria-label="Chart metric" bind:value={metricKey}>
        {#each FUNDAMENTAL_METRICS as metric (metric.key)}
          <option value={metric.key}>{metric.label}</option>
        {/each}
      </NativeSelect>
      <Button
        variant="outline"
        data-testid="de-hist-csv"
        disabled={periods.length === 0}
        onclick={() =>
          downloadCsv(`${symbol}_fundamentals_${periodType}.csv`, historicalToCsv(periods))}
      >
        Download CSV
      </Button>
    </div>
  </Card.Header>
  <Card.Content class="flex flex-col gap-3">
    {#if query.isLoading}
      <p class={muted}>Loading fundamentals history…</p>
    {:else if query.error}
      <Alert.Root variant="destructive">
        <Alert.Description>Fundamentals history unavailable</Alert.Description>
      </Alert.Root>
    {:else if periods.length === 0}
      <p class={muted}>No fundamentals history found for the selected criteria</p>
    {:else}
      <div data-testid="de-hist-chart">
        <IndexChart
          label="{selected.label} of {symbol} by fiscal period"
          summary="{selected.label} of {symbol} over the {periods.length} fiscal periods loaded, in the order filed; a period without the metric is a gap."
          series={[
            {
              name: selected.label,
              values: periods.map((p) => metricValue(p, selected) ?? undefined),
            },
          ]}
          positions={periods.map((p) => p.fiscalPeriod)}
          positionHeader="Period"
          format={fmtMetric}
          height={240}
        />
      </div>
      <div data-testid="de-hist-table">
        <DataTable
          label="Fundamentals of {symbol} by fiscal period"
          {columns}
          rows={periods}
          key={(period) => place.get(period) ?? ''}
          pageSize={25}
          newer="Previous"
          older="Next"
        >
          {#snippet cell(period, column)}
            {#if column.key === 'fiscalPeriod'}
              <span class="font-semibold">{period.fiscalPeriod}</span>
            {:else if column.key === 'currency'}
              <span data-provenance="currency">{period.currency || '—'}</span>
            {:else if column.key === 'source'}
              <span data-provenance="source">{period.source || '—'}</span>
            {:else if column.value}
              {column.value(period)}
            {:else}
              {@const metric = FUNDAMENTAL_METRICS.find((m) => m.name === column.key)}
              {#if metric}
                {fmtMetric(metricValue(period, metric))}
                {#if needsUsdMark(metric.name, period.currency)}
                  <span class="text-(length:--font-size-meta) text-muted-foreground">USD</span>
                {/if}
              {/if}
            {/if}
          {/snippet}
        </DataTable>
      </div>
    {/if}
    {#if query.hasNextPage}
      <Button
        variant="outline"
        class="self-center"
        data-testid="de-hist-loadmore"
        disabled={query.isFetchingNextPage}
        aria-busy={query.isFetchingNextPage}
        onclick={() => void query.fetchNextPage()}
      >
        Load more
      </Button>
    {/if}
  </Card.Content>
</Card.Root>
