<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { Alert, Button, Page, PageHeader, cn } from '@hom3lab/tenant-kit-ui';
  import { createQuery } from '@tanstack/svelte-query';
  import { marketDataClient } from '@/lib/browserClients/marketDataClient';
  import { traderConfigClient } from '@/lib/browserClients/traderConfigClient';
  import { TIMEFRAME_ENUM, type Timeframe } from '@/lib/chart';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { useIndicatorSeries } from '@/lib/client/useIndicatorSeries';
  import { useOhlcBars } from '@/lib/client/useOhlcBars';
  import { useOpportunities } from '@/lib/client/useOpportunities';
  import { useOrders } from '@/lib/client/useOrders';
  import { usePortfolio, usePosition } from '@/lib/client/usePortfolio';
  import { useGetStrategy } from '@/lib/client/useStrategyDefinitions';
  import { useWatchlists } from '@/lib/client/useWatchlists';
  import Breadcrumb from '@/lib/components/Breadcrumb.svelte';
  import OhlcBlock from '@/lib/components/OhlcBlock.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import MuteForStrategy from '@/lib/components/insights/MuteForStrategy.svelte';
  import SignalReadiness from '@/lib/components/insights/SignalReadiness.svelte';
  import AccountNotice from '@/lib/components/trader/AccountNotice.svelte';
  import SymbolPanelGroup from '@/lib/components/trader/SymbolPanelGroup.svelte';
  import SymbolScreening from '@/lib/components/trader/SymbolScreening.svelte';
  import SymbolSectionNav from '@/lib/components/trader/SymbolSectionNav.svelte';
  import { HISTORY_CONFIG_TIMEOUT_MS } from '@/lib/deadlines';
  import { readHistoryBars, windowIndicatorSeries } from '@/lib/indicatorChart';
  import { fmtPct, fmtUsd, pnlClass } from '@/lib/money';
  import { opportunityChipLabel } from '@/lib/opportunityShared';
  import { isNotFoundError } from '@/lib/scoreDisplay';
  import BackfillPanel from './BackfillPanel.svelte';
  import BacktestsPanel from './BacktestsPanel.svelte';
  import FundamentalsCard from './FundamentalsCard.svelte';
  import IndicatorsCard from './IndicatorsCard.svelte';
  import OpportunityPanel from './OpportunityPanel.svelte';
  import PositionPanel from './PositionPanel.svelte';
  import PriceChartCard from './PriceChartCard.svelte';
  import RiskExitPanel from './RiskExitPanel.svelte';
  import SymbolOrders from './SymbolOrders.svelte';
  import WhyHeldPanel from './WhyHeldPanel.svelte';

  // The unified symbol page: chart, orders and research for any symbol, held or not. Mounted once per symbol.
  let { symbol, seedStrategy }: { symbol: string; seedStrategy: string } = $props();

  const accounts = useAccountState();
  const scope = () => ({
    mode: accounts.selectedMode,
    selectedAccountId: accounts.selectedAccountId,
  });
  const positionQuery = usePosition(() => ({ ...scope(), symbol }));
  const portfolio = usePortfolio(scope);
  const ordersQuery = useOrders(() => ({ ...scope(), filters: { symbol } }));
  const position = $derived(positionQuery.data?.symbol ? positionQuery.data : undefined);
  const orders = $derived(ordersQuery.data?.orders ?? []);

  // A position carries no strategy: the owner shown is the one most of the symbol's orders name.
  const owningStrategy = $derived.by(() => {
    const counts: Record<string, number> = {};
    for (const o of orders)
      if (o.strategyId) counts[o.strategyId] = (counts[o.strategyId] ?? 0) + 1;
    return Object.entries(counts).sort((a, b) => b[1] - a[1])[0]?.[0] ?? '';
  });

  // No RPC answers "is it on a watchlist": the bindings are authoritative, the flat symbols a legacy fallback.
  const watchlists = useWatchlists();
  const membership = $derived.by(() => {
    let watchlisted = false;
    let boundStrategyId = '';
    for (const list of watchlists.data?.watchlists ?? []) {
      for (const binding of list.bindings) {
        if (binding.symbol.toUpperCase() !== symbol) continue;
        watchlisted = true;
        if (binding.strategyId) boundStrategyId = binding.strategyId;
      }
      if (!watchlisted && list.symbols.some((s) => s.toUpperCase() === symbol)) watchlisted = true;
    }
    return { watchlisted, boundStrategyId };
  });

  // The strategy of the strategy-scoped panels: the pick, else the address, else the watchlist binding.
  let pickedStrategyId = $state<string>();
  const strategyId = $derived(pickedStrategyId ?? (seedStrategy || membership.boundStrategyId));
  function pickStrategy(id: string) {
    pickedStrategyId = id;
    const url = new URL(location.href);
    url.searchParams.set('strategy', id);
    // Shallow: the address follows the pick, and nothing is loaded again.
    void goto(url.pathname + url.search + url.hash, {
      state: page.state,
      shallow: true,
      replace: true,
    });
  }

  // Filtered by symbol on the server, so the rows are seen whatever their rank in the queue.
  const opportunities = useOpportunities(() => ({ symbol }));
  const symbolOpportunities = $derived(
    (opportunities.data?.pages.flatMap((p) => p.opportunities) ?? []).filter(
      (o) => o.symbol === symbol,
    ),
  );
  const headerOpp = $derived(symbolOpportunities[0]);
  // A symbol outside the queue still gets a price, and nothing else: no levels are made up for it.
  const latestPrice = createQuery(() => ({
    queryKey: ['latest-price', symbol],
    queryFn: async () => (await marketDataClient.getLatestPrice({ symbol })).lastPrice,
    enabled: Boolean(symbol) && !headerOpp,
    retry: false,
  }));
  const livePrice = $derived(headerOpp ? headerOpp.livePrice : latestPrice.data);
  const ohlc = useOhlcBars(() => (symbol ? [symbol] : []));

  // The history depth: an error, a timeout or an absent key reads as the default, so it never blocks the chart.
  const historyConfig = createQuery(() => ({
    queryKey: ['ui-chart-history-config'],
    queryFn: async () =>
      (
        await traderConfigClient.getConfig(
          { namespace: 'ui' },
          { timeoutMs: HISTORY_CONFIG_TIMEOUT_MS },
        )
      ).values,
    staleTime: Infinity,
    retry: false,
  }));
  const historyBars = $derived(readHistoryBars(historyConfig.data ?? {}));
  const timeframe: Timeframe = '1Day';
  const barsQuery = createQuery(() => ({
    queryKey: ['symbol-bars', symbol, historyBars],
    queryFn: () =>
      marketDataClient.getBars({
        symbol,
        timeframe,
        timeframeEnum: TIMEFRAME_ENUM[timeframe],
        page: { pageSize: historyBars },
      }),
    enabled: Boolean(symbol) && !historyConfig.isPending,
    refetchInterval: 300_000,
  }));
  const bars = $derived(barsQuery.data?.bars ?? []);
  // Every fetched bar goes to the indicators; a bar without a time would break the closes↔times alignment.
  const timed = $derived(bars.filter((bar) => bar.time));

  const strategy = useGetStrategy(() => strategyId || undefined);
  const hasComponents = $derived((strategy.data?.components.length ?? 0) > 0);
  // The series are asked for only once the strategy is known to have something to chart.
  const series = useIndicatorSeries(() => ({
    strategyId: hasComponents ? strategyId : '',
    symbol,
    closes: timed.map((bar) => bar.close),
    times: timed.map((bar) => bar.time!),
  }));
  const indicatorsLoading = $derived(
    Boolean(strategyId) && (strategy.isPending || (hasComponents && !series.data)),
  );
  const indicators = $derived(
    strategyId && hasComponents && series.data
      ? windowIndicatorSeries(series.data, historyBars)
      : undefined,
  );

  // A symbol that is not held answers NotFound, the common case: a notice, not a failure.
  const failed = $derived(positionQuery.error && !isNotFoundError(positionQuery.error));
  // With no mode known the position is never asked for: only the accounts still loading are waited for.
  const waiting = $derived(
    accounts.selectedMode ? positionQuery.isPending : accounts.status === 'loading',
  );
  const notHeld = $derived(
    !!accounts.selectedMode && !positionQuery.isPending && !failed && !position,
  );

  const ticketHref = $derived(
    `/trader/orders/new?symbol=${encodeURIComponent(symbol)}&from=symbol`,
  );
  const GROUPS = [
    { id: 'overview', label: 'Overview' },
    { id: 'trade', label: 'Trade' },
    { id: 'research', label: 'Research' },
    { id: 'analysis', label: 'Analysis' },
  ];
  const tradePanels = $derived([
    ...(position
      ? [
          { id: 'position-stats', label: 'Position' },
          { id: 'risk-exit', label: 'Risk & exit' },
          ...(owningStrategy ? [{ id: 'why-held', label: 'Why it’s held' }] : []),
        ]
      : []),
    { id: 'orders', label: 'Orders & fills' },
  ]);
  const opportunityPanels = $derived(
    symbolOpportunities.map((o) => ({ id: o.opportunityKey, label: opportunityChipLabel(o) })),
  );
  const ANALYSIS_PANELS = [
    { id: 'backtests', label: 'Backtests' },
    { id: 'coverage', label: 'Backfill coverage' },
  ];
  // Clears the section nav, which sticks to the top (SymbolSectionNav).
  const SECTION = 'scroll-mt-16';
</script>

{#snippet tradePanel(id: string)}
  {#if id === 'orders'}
    {#if accounts.selectedMode}
      <SymbolOrders {symbol} {orders} />
    {:else}
      <AccountNotice what="orders" />
    {/if}
  {:else if position}
    {#if id === 'position-stats'}
      <PositionPanel {position} equity={Number(portfolio.data?.equity ?? 0)} {owningStrategy} />
    {:else if id === 'risk-exit'}
      <RiskExitPanel {position} />
    {:else}
      <WhyHeldPanel {position} {owningStrategy} />
    {/if}
  {/if}
{/snippet}

{#snippet opportunityPanel(id: string)}
  {@const opportunity = symbolOpportunities.find((o) => o.opportunityKey === id)}
  {#if opportunity}<OpportunityPanel {opportunity} />{/if}
{/snippet}

{#snippet analysisPanel(id: string)}
  {#if id === 'backtests'}
    <BacktestsPanel {symbol} {strategyId} onStrategyChange={pickStrategy} />
  {:else}
    <BackfillPanel {symbol} />
  {/if}
{/snippet}

<Page.Root width="fluid">
  <!-- The first crumb is always the queue, whatever page the person came from. -->
  <Breadcrumb
    label="Position path"
    items={[{ label: 'Opportunities', href: '/insights/opportunities' }, { label: symbol }]}
  />
  <PageHeader title={symbol}>
    {#snippet actions()}
      <Button href={ticketHref} data-drawer="Place order">Place order</Button>
    {/snippet}
  </PageHeader>
  {#if livePrice !== undefined || ohlc.bars.get(symbol)}
    <p class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
      {#if livePrice !== undefined}
        <span
          class="font-mono text-(length:--font-size-lead) tabular-nums"
          data-testid="detail-live-price"
        >
          {fmtUsd(livePrice)}
        </span>
      {/if}
      {#if headerOpp?.changePct !== undefined}
        <span
          class={cn(
            'font-mono text-(length:--font-size-secondary) tabular-nums',
            pnlClass(headerOpp.changePct),
          )}
          data-testid="detail-change"
        >
          {fmtPct(headerOpp.changePct)}
        </span>
      {/if}
      <OhlcBlock data={ohlc.bars.get(symbol)} testId="detail-ohlc" />
    </p>
  {/if}

  {#if waiting}
    <div class="flex flex-col gap-3" data-testid="position-loading">
      <Skeleton class="h-16 w-full" />
      <Skeleton class="h-64 w-full" />
    </div>
  {:else if failed}
    <Alert.Root variant="destructive">
      <Alert.Description>Failed to load position: {positionQuery.error?.message}</Alert.Description>
    </Alert.Root>
  {:else}
    <SymbolSectionNav groups={GROUPS} />
  {/if}

  <Page.Grid id="overview" class={SECTION}>
    <PriceChartCard
      {symbol}
      {bars}
      readAt={barsQuery.dataUpdatedAt}
      pending={barsQuery.isPending}
      error={barsQuery.error?.message ?? null}
      {indicators}
      avg={Number(position?.avgEntryPrice ?? 0)}
      stop={Number(position?.stopPrice ?? 0)}
      last={Number(position?.currentPrice ?? 0)}
      target={headerOpp?.targetPrice}
      signalStop={headerOpp?.stopPrice}
    />
    <IndicatorsCard
      {symbol}
      {strategyId}
      onStrategyChange={pickStrategy}
      loading={indicatorsLoading}
      {indicators}
    />
  </Page.Grid>

  <Page.Grid id="trade" class={SECTION}>
    <SymbolPanelGroup
      title="Trade"
      label="Trade panels"
      class="col-span-full"
      panels={tradePanels}
      panel={tradePanel}
    >
      {#snippet actions()}
        <Button
          variant="outline"
          class="max-w-full text-center whitespace-normal"
          href={ticketHref}
          data-drawer="Place order"
        >
          Place order
        </Button>
      {/snippet}
    </SymbolPanelGroup>
  </Page.Grid>

  <!-- Neither side of the watchlist split is drawn while membership loads: no flash of the wrong one. -->
  <Page.Grid id="research" class={SECTION}>
    {#if watchlists.isPending}
      <Skeleton class="col-span-full h-24" />
    {:else}
      <SymbolPanelGroup
        title="Opportunities"
        label="Opportunities"
        panels={opportunityPanels}
        panel={opportunityPanel}
      />
      <FundamentalsCard {symbol} />
      {#if membership.watchlisted}
        <SignalReadiness {symbol} {strategyId} onStrategyChange={pickStrategy} />
        <MuteForStrategy {symbol} />
      {:else}
        <SymbolScreening {symbol} />
      {/if}
    {/if}
  </Page.Grid>

  <Page.Grid id="analysis" class={SECTION}>
    <SymbolPanelGroup
      title="Analysis"
      label="Analysis panels"
      class="col-span-full"
      panels={ANALYSIS_PANELS}
      panel={analysisPanel}
    />
  </Page.Grid>

  {#if !accounts.selectedMode}
    <AccountNotice what="the position" />
  {:else if notHeld}
    <Alert.Root>
      <Alert.Description>
        No {accounts.selectedMode} position in {symbol || 'this symbol'}. You do not hold this
        symbol in the selected account.
      </Alert.Description>
    </Alert.Root>
  {/if}
</Page.Root>
