<script lang="ts">
  import { Alert, Button, Card, Chart } from '@hom3lab/tenant-kit-ui';
  import {
    barsToCsv,
    downloadCsv,
    latestBarMillis,
    useBars,
    type Bar,
  } from '@/lib/client/useDataExplorer';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import { timestampToDate, timestampToMillis } from '@/lib/protoTime';
  import { SERIES_PALETTE } from '@/lib/seriesPalette';
  import { fmtNum, fmtRefreshed } from './dataExplorerFormat';

  // A symbol's stored daily bars: the close as a chart, every bar in a table, and the CSV of what is loaded.
  let { symbol, start, end }: { symbol: string; start?: Date; end?: Date } = $props();

  const query = useBars(() => ({ symbol, start, end }));
  const bars = $derived<Bar[]>(query.data?.pages.flatMap((p) => p.bars) ?? []);
  const day = (bar: Bar) => timestampToDate(bar.time)?.toISOString().slice(0, 10) ?? '—';
  const closes = $derived(
    bars
      .map((bar) => ({
        time: Math.floor((timestampToMillis(bar.time) ?? 0) / 1000),
        value: bar.close,
      }))
      .filter((point) => point.time > 0)
      .sort((a, b) => a.time - b.time),
  );
  // The CSV's range part: the chosen dates, or `bars` without both.
  const rangeTag = $derived(
    start && end ? `${start.toISOString().slice(0, 10)}_${end.toISOString().slice(0, 10)}` : 'bars',
  );

  const columns: Column<Bar>[] = [
    { key: 'time', header: 'Time', value: day },
    { key: 'open', header: 'Open', numeric: true, value: (bar) => fmtNum(bar.open) },
    { key: 'high', header: 'High', numeric: true, value: (bar) => fmtNum(bar.high) },
    { key: 'low', header: 'Low', numeric: true, value: (bar) => fmtNum(bar.low) },
    { key: 'close', header: 'Close', numeric: true, value: (bar) => fmtNum(bar.close) },
    { key: 'volume', header: 'Volume', numeric: true, value: (bar) => String(bar.volume) },
  ];
  const place = $derived(new Map(bars.map((bar, i) => [bar, String(i)])));
</script>

<Card.Root>
  <Card.Header class="flex flex-row flex-wrap items-center justify-between gap-2">
    <Card.Title level={2}>Daily bars</Card.Title>
    <span
      class="text-(length:--font-size-meta) text-muted-foreground"
      data-testid="de-bars-refreshed"
    >
      Last refreshed: {fmtRefreshed(latestBarMillis(bars))}
    </span>
    <Button
      variant="outline"
      data-testid="de-bars-csv"
      disabled={bars.length === 0}
      onclick={() => downloadCsv(`${symbol}_1Day_${rangeTag}.csv`, barsToCsv(bars))}
    >
      Download CSV
    </Button>
  </Card.Header>
  <Card.Content class="flex flex-col gap-3">
    {#if query.isLoading}
      <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading bars…</p>
    {:else if query.error}
      <Alert.Root variant="destructive">
        <Alert.Description>Bars unavailable</Alert.Description>
      </Alert.Root>
    {:else if bars.length === 0}
      <p class="text-(length:--font-size-secondary) text-muted-foreground">
        No OHLCV data found for the selected criteria
      </p>
    {:else}
      <div data-testid="de-bars-chart">
        <Chart
          label="Daily close of {symbol}"
          summary="The daily close of {symbol} over the {bars.length} bars loaded."
          panes={[
            {
              series: [
                { type: 'line', name: 'Close', color: SERIES_PALETTE[0].token, data: closes },
              ],
            },
          ]}
          format={fmtNum}
          source="Stored daily bars; the newest is of {fmtRefreshed(latestBarMillis(bars))}."
        />
      </div>
      <div data-testid="de-bars-table">
        <DataTable
          label="Daily bars of {symbol}"
          {columns}
          rows={bars}
          key={(bar) => place.get(bar) ?? ''}
          pageSize={25}
          newer="Previous"
          older="Next"
        />
      </div>
    {/if}
    {#if query.hasNextPage}
      <Button
        variant="outline"
        class="self-center"
        data-testid="de-bars-loadmore"
        disabled={query.isFetchingNextPage}
        aria-busy={query.isFetchingNextPage}
        onclick={() => void query.fetchNextPage()}
      >
        Load more
      </Button>
    {/if}
  </Card.Content>
</Card.Root>
