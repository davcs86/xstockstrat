<script lang="ts">
  import { Alert, Card, Chart, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import { createQuery } from '@tanstack/svelte-query';
  import { marketDataClient } from '@/lib/browserClients/marketDataClient';
  import SuggestInput from '@/lib/components/SuggestInput.svelte';
  import { TIMEFRAME_ENUM, mapBars, type Timeframe } from '@/lib/chart';
  import { errMessage } from '@/lib/errMessage';

  // The dashboard's daily candles of one symbol. Only 1d exists platform-wide, so there is no timeframe choice.
  const TIMEFRAME: Timeframe = '1Day';
  const BAR_COUNTS = [50, 100, 200];
  // A left-open chart reads again, so a bar the ingester added shows without a reload.
  const DAILY_POLL_MS = 300_000;

  const assets = createQuery(() => ({
    queryKey: ['chart-assets'],
    queryFn: async () => {
      const res = await marketDataClient.listAssets({
        assetClass: 'us_equity',
        tradableOnly: true,
      });
      return res.assets.map((a) => a.symbol).filter(Boolean);
    },
    staleTime: Infinity,
  }));
  const symbols = $derived(assets.data ?? []);

  let typed = $state('');
  let symbol = $state('');
  let barCount = $state('100');
  // The first listed symbol until one is chosen; what is typed becomes the chart's symbol once it is a listed one.
  $effect(() => {
    if (!symbol && symbols.length > 0) typed = symbol = symbols[0];
  });
  $effect(() => {
    const wanted = typed.trim().toUpperCase();
    if (symbols.includes(wanted)) symbol = wanted;
  });

  const bars = createQuery(() => ({
    queryKey: ['chart-bars', symbol, barCount],
    enabled: !!symbol,
    queryFn: async () => {
      const res = await marketDataClient.getBars({
        symbol,
        timeframe: TIMEFRAME,
        timeframeEnum: TIMEFRAME_ENUM[TIMEFRAME],
        page: { pageSize: Number(barCount) },
      });
      return mapBars(res.bars);
    },
    refetchInterval: DAILY_POLL_MS,
  }));
  const candles = $derived(bars.data ?? []);
  const last = $derived(candles.at(-1));
</script>

<Card.Root class="col-span-full">
  <Card.Header class="flex-row flex-wrap items-center gap-2">
    <Card.Title level={2} class="mr-auto">Chart</Card.Title>
    {#if symbols.length > 0}
      <SuggestInput
        class="w-32 uppercase"
        aria-label="Chart symbol"
        placeholder="Symbol"
        options={symbols}
        bind:value={typed}
      />
    {/if}
    <NativeSelect aria-label="Bars" bind:value={barCount}>
      {#each BAR_COUNTS as count (count)}<option value={String(count)}>{count} bars</option>{/each}
    </NativeSelect>
  </Card.Header>
  <Card.Content class="flex flex-col gap-3" data-testid="chart-container">
    {#if bars.isError}
      <Alert.Root variant="destructive">
        <Alert.Description>{errMessage(bars.error)}</Alert.Description>
      </Alert.Root>
    {:else if assets.isError}
      <Alert.Root variant="destructive">
        <Alert.Description>Symbol list unavailable</Alert.Description>
      </Alert.Root>
    {:else if !symbol || bars.isLoading}
      <p class="text-muted-foreground">Loading…</p>
    {:else}
      <Chart
        label="{symbol} daily candles"
        summary={last
          ? `${symbol}: ${candles.length} daily bars, the last closing at ${last.close}.`
          : `${symbol} has no daily bars.`}
        source="Daily bars from the market data service, read {new Date(
          bars.dataUpdatedAt,
        ).toLocaleString()}."
        panes={[
          {
            series: [{ type: 'candles', name: symbol, data: candles, up: '--buy', down: '--sell' }],
          },
        ]}
      />
    {/if}
  </Card.Content>
</Card.Root>
