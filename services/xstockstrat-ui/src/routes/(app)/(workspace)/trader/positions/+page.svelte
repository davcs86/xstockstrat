<script lang="ts">
  import {
    Alert,
    Badge,
    Button,
    Card,
    Field,
    Input,
    NativeSelect,
    Page,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import Info from '@lucide/svelte/icons/info';
  import { createQuery } from '@tanstack/svelte-query';
  import {
    MarkSource,
    PositionSide,
    type Position,
  } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import { APP_NAME } from '@/lib/app';
  import { traderConfigClient } from '@/lib/browserClients/traderConfigClient';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { usePositions } from '@/lib/client/usePortfolio';
  import { useReconciliationStatus } from '@/lib/client/useReconciliationStatus';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import EnumBadge from '@/lib/components/EnumBadge.svelte';
  import MarkBadge from '@/lib/components/MarkBadge.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import StatTile from '@/lib/components/StatTile.svelte';
  import AccountNotice from '@/lib/components/trader/AccountNotice.svelte';
  import PositionSheet from '@/lib/components/trader/PositionSheet.svelte';
  import { formatLastRun } from '@/lib/formatLastRun';
  import { fmtPct, fmtSignedUsd, fmtUsd, pnlClass } from '@/lib/money';
  import { HALT_SOURCE, POSITION_RISK_FLAG } from '@/lib/opportunityShared';
  import { PNL_UNAVAILABLE_LABEL } from '@/lib/portfolioTotals';
  import { fmtR, isExitFlag, openR, sideLabel } from '@/lib/positionRisk';

  // Exposure: what each open position risks and what would trigger an exit. The broker owns the P&L.
  type PnlFilter = 'all' | 'winners' | 'losers';
  const DASH = '—';
  const UNCLASSIFIED = 'Unclassified';
  // No quote and no recent close: there is no value or P&L to show, never a made-up $0.
  const unpriced = (p: Position) => p.markSource === MarkSource.NONE;

  const accounts = useAccountState();
  const mode = $derived(accounts.selectedMode);
  let symbol = $state('');
  let side = $state(String(PositionSide.UNSPECIFIED));
  let pnlFilter = $state<PnlFilter>('all');
  let pageToken = $state('');
  let pageStack = $state<string[]>([]);
  let selected = $state.raw<Position | null>(null);

  // Any change of a server filter goes back to the first page.
  function resetPaging() {
    pageToken = '';
    pageStack = [];
  }

  const query = usePositions(() => ({
    mode,
    selectedAccountId: accounts.selectedAccountId,
    filters: {
      symbol: symbol.trim().toUpperCase(),
      side: Number(side) as PositionSide,
      pageToken,
    },
  }));
  const positions = $derived(
    (query.data?.positions ?? []).filter((p) => {
      const pnl = Number(p.unrealizedPnl ?? 0);
      return pnlFilter === 'winners' ? pnl > 0 : pnlFilter === 'losers' ? pnl < 0 : true;
    }),
  );
  const nextPageToken = $derived(query.data?.page?.nextPageToken ?? '');

  // Weight is the share of the loaded page's gross market value: an approximation of portfolio weight.
  const totalGrossMV = $derived(
    positions.reduce((sum, p) => sum + Math.abs(Number(p.marketValue ?? 0)), 0),
  );
  const weight = (p: Position) =>
    totalGrossMV ? Math.abs(Number(p.marketValue ?? 0)) / totalGrossMV : 0;
  const totalRiskAtStops = $derived(positions.reduce((s, p) => s + Number(p.riskAtStop ?? 0), 0));
  const largestFactor = $derived.by(() => {
    const weights: Record<string, number> = {};
    for (const p of positions) {
      const factor = p.factor || UNCLASSIFIED;
      weights[factor] = (weights[factor] ?? 0) + weight(p);
    }
    return Object.entries(weights).sort((a, b) => b[1] - a[1])[0];
  });
  const tickers = (list: Position[]) =>
    list
      .slice(0, 3)
      .map((p) => p.symbol)
      .join(' · ') || undefined;
  const pastTarget = $derived(positions.filter((p) => (openR(p) ?? 0) >= 2));
  const stopsWithin2 = $derived(
    positions.filter((p) => {
      const distance = Number(p.stopDistancePct ?? 0);
      return p.stopPrice && distance > 0 && distance <= 0.02;
    }),
  );
  const exitFlagCount = $derived(positions.filter(isExitFlag).length);

  const reconciliation = useReconciliationStatus(() => accounts.selectedAccountId);
  const selectedAccount = $derived(accounts.selectedAccount);
  // The platform-wide state is checked first: one restriction is shown, never both.
  const platformTradingState = createQuery(() => ({
    queryKey: ['platform-trading-state'],
    queryFn: async () => {
      const resp = await traderConfigClient.getConfig({ namespace: 'platform' });
      // The map is keyed by the namespace-relative stored key.
      return resp.values['trading_state']?.value.case === 'stringVal'
        ? resp.values['trading_state'].value.value
        : null;
    },
    refetchInterval: 30_000,
  }));
  const platformRestricted = $derived(
    platformTradingState.data === 'REDUCE_ONLY' || platformTradingState.data === 'HALTED',
  );
  const healthyAt = $derived(
    !reconciliation.data?.hasUnresolvedMismatch &&
      !platformRestricted &&
      !selectedAccount?.halted &&
      !selectedAccount?.brokerUnreachable
      ? reconciliation.data?.lastReconciledAt
      : null,
  );

  const columns = $derived<Column<Position>[]>([
    { key: 'symbol', header: 'Asset', sort: (a, b) => a.symbol.localeCompare(b.symbol) },
    { key: 'side', header: 'Side', value: (p) => sideLabel(p.qty) },
    {
      key: 'qty',
      header: 'Qty',
      numeric: true,
      value: (p) => String(p.qty),
      sort: byNumber((p) => p.qty),
    },
    { key: 'price', header: 'Price', numeric: true, sort: byNumber((p) => p.currentPrice) },
    {
      key: 'avgEntry',
      header: 'Avg Entry',
      numeric: true,
      value: (p) => fmtUsd(p.avgEntryPrice),
      sort: byNumber((p) => p.avgEntryPrice),
    },
    {
      key: 'costBasis',
      header: 'Cost Basis',
      numeric: true,
      value: (p) => fmtUsd(p.costBasis),
      sort: byNumber((p) => p.costBasis),
    },
    {
      key: 'marketValue',
      header: 'Market Value',
      numeric: true,
      value: (p) => (unpriced(p) ? DASH : fmtUsd(p.marketValue)),
      sort: byNumber((p) => p.marketValue),
    },
    { key: 'dayPnlUsd', header: "Today's P/L ($)", numeric: true, sort: byNumber((p) => p.dayPnl) },
    {
      key: 'dayPnlPct',
      header: "Today's P/L (%)",
      numeric: true,
      sort: byNumber((p) => p.dayPnlPct),
    },
    {
      key: 'totalPnlUsd',
      header: 'Total P/L ($)',
      numeric: true,
      sort: byNumber((p) => p.unrealizedPnl),
    },
    {
      key: 'totalPnlPct',
      header: 'Total P/L (%)',
      numeric: true,
      sort: byNumber((p) => p.unrealizedPnlPct),
    },
    {
      key: 'weight',
      header: 'Weight',
      numeric: true,
      value: (p) => `${(weight(p) * 100).toFixed(1)}%`,
      sort: byNumber(weight),
    },
    {
      key: 'openR',
      header: 'Open R',
      numeric: true,
      sort: byNumber((p) => openR(p) ?? Number.NEGATIVE_INFINITY),
    },
    {
      key: 'riskAtStop',
      header: 'Risk at stop',
      numeric: true,
      value: (p) => (p.riskAtStop ? `-${fmtUsd(p.riskAtStop)}` : DASH),
      sort: byNumber((p) => p.riskAtStop),
    },
    { key: 'exitRule', header: 'Exit rule', value: (p) => p.exitRule || DASH },
    { key: 'factor', header: 'Factor', value: (p) => p.factor || UNCLASSIFIED },
    {
      key: 'stopDist',
      header: 'Stop dist',
      numeric: true,
      value: (p) => (p.stopPrice ? fmtPct(p.stopDistancePct) : DASH),
      sort: byNumber((p) => p.stopDistancePct),
    },
    { key: 'flag', header: 'Flag' },
    { key: 'trade', header: 'Trade' },
  ]);

  function byNumber(read: (p: Position) => number | undefined) {
    return (a: Position, b: Position) => Number(read(a) ?? 0) - Number(read(b) ?? 0);
  }
</script>

<svelte:head><title>Exposure · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid">
  <PageHeader
    title="Exposure"
    description="What each position is risking and what would trigger an exit — your broker has the P&L."
  >
    {#snippet actions()}
      {#if exitFlagCount > 0}
        <Button variant="outline" href="/insights/opportunities">
          {exitFlagCount} exit flag{exitFlagCount === 1 ? '' : 's'} in queue →
        </Button>
      {/if}
    {/snippet}
  </PageHeader>
  <!-- Nothing is said while all is well and no run is on record. -->
  {#if platformRestricted}
    <p>
      <Badge class="tone-destructive">
        Trading {platformTradingState.data === 'HALTED' ? 'halted' : 'reduce-only'} platform-wide
      </Badge>
    </p>
  {:else if selectedAccount?.halted}
    <p class="flex flex-wrap items-center gap-1.5 text-(length:--font-size-secondary)">
      <span class="font-semibold text-destructive">
        Account halted: {selectedAccount.haltReason}
      </span>
      <EnumBadge render={HALT_SOURCE[selectedAccount.haltSource]} />
    </p>
  {:else if healthyAt}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      {formatLastRun(healthyAt, Date.now())}
    </p>
  {/if}

  <Page.Grid>
    {#if positions.length > 0}
      <Card.Root class="col-span-full">
        <Card.Content class="grid grid-cols-2 md:grid-cols-4">
          <StatTile
            size="md"
            label="Total risk at stops"
            value={fmtUsd(totalRiskAtStops)}
            tone="loss"
            sub="if every stop filled"
          />
          <StatTile
            size="md"
            label="Largest factor"
            value={largestFactor
              ? `${largestFactor[0]} ${(largestFactor[1] * 100).toFixed(0)}%`
              : DASH}
            tone="paper"
            sub={tickers(
              positions.filter((p) => (p.factor || UNCLASSIFIED) === largestFactor?.[0]),
            )}
          />
          <StatTile
            size="md"
            label="Positions past target"
            value={pastTarget.length}
            tone="gain"
            sub={tickers(pastTarget)}
          />
          <StatTile
            size="md"
            label="Stops within 2%"
            value={stopsWithin2.length}
            tone="loss"
            sub={tickers(stopsWithin2)}
          />
        </Card.Content>
      </Card.Root>
    {/if}

    <Card.Root class="col-span-full">
      <Card.Header><Card.Title level={2}>Open positions</Card.Title></Card.Header>
      <Card.Content class="flex flex-col gap-3">
        <div class="flex flex-wrap items-end gap-2">
          <Field label="Symbol">
            {#snippet children(control)}
              <Input
                {...control}
                class="w-40 font-mono"
                placeholder="All symbols"
                bind:value={symbol}
                oninput={resetPaging}
              />
            {/snippet}
          </Field>
          <Field label="Side">
            {#snippet children(control)}
              <NativeSelect {...control} bind:value={side} onchange={resetPaging}>
                <option value={String(PositionSide.UNSPECIFIED)}>All sides</option>
                <option value={String(PositionSide.LONG)}>Long</option>
                <option value={String(PositionSide.SHORT)}>Short</option>
              </NativeSelect>
            {/snippet}
          </Field>
          <Field label="P&L">
            {#snippet children(control)}
              <NativeSelect {...control} bind:value={pnlFilter}>
                <option value="all">All</option>
                <option value="winners">Winners</option>
                <option value="losers">Losers</option>
              </NativeSelect>
            {/snippet}
          </Field>
        </div>

        {#if !mode}
          <AccountNotice what="positions" />
        {:else if query.isLoading}
          <div class="flex flex-col gap-2" data-testid="positions-loading">
            {#each [0, 1, 2, 3] as i (i)}<Skeleton class="h-10 w-full" />{/each}
          </div>
        {:else if query.isError}
          <Alert.Root variant="destructive">
            <Alert.Description>Failed to load positions</Alert.Description>
          </Alert.Root>
        {:else if positions.length === 0}
          <p class="font-semibold">No open {mode} positions</p>
          <p class="text-(length:--font-size-secondary) text-muted-foreground">
            Positions you hold in this account will show here.
          </p>
        {:else}
          <DataTable
            label="Open positions"
            {columns}
            rows={positions}
            key={(p) => `${p.accountId ?? ''}-${p.symbol}`}
          >
            {#snippet cell(position, column)}
              {#if column.key === 'symbol'}
                <span class="flex items-center gap-1">
                  <a
                    href="/trader/positions/{encodeURIComponent(position.symbol)}"
                    class="inline-flex min-h-11 min-w-11 items-center font-mono font-semibold text-primary-ink hover:underline"
                  >
                    {position.symbol}
                  </a>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Details for {position.symbol}"
                    title="Details for {position.symbol}"
                    onclick={() => (selected = position)}
                  >
                    <Info aria-hidden="true" />
                  </Button>
                </span>
              {:else if column.key === 'price'}
                <span class="inline-flex items-center justify-end gap-1.5">
                  {unpriced(position) ? DASH : fmtUsd(position.currentPrice)}
                  <MarkBadge {position} />
                </span>
              {:else if column.key === 'dayPnlUsd' || column.key === 'dayPnlPct'}
                {#if unpriced(position)}
                  {DASH}
                {:else if position.offlineStateUnavailable}
                  <span class="text-muted-foreground">{PNL_UNAVAILABLE_LABEL}</span>
                {:else}
                  <span class={pnlClass(position.dayPnl)}>
                    {column.key === 'dayPnlUsd'
                      ? fmtSignedUsd(position.dayPnl)
                      : fmtPct(position.dayPnlPct)}
                  </span>
                {/if}
              {:else if column.key === 'totalPnlUsd' || column.key === 'totalPnlPct'}
                {#if unpriced(position)}
                  {DASH}
                {:else}
                  <span class={pnlClass(position.unrealizedPnl)}>
                    {column.key === 'totalPnlUsd'
                      ? fmtSignedUsd(position.unrealizedPnl)
                      : fmtPct(position.unrealizedPnlPct)}
                  </span>
                {/if}
              {:else if column.key === 'openR'}
                {@const r = openR(position)}
                <span class={r === null ? '' : pnlClass(r)}>{fmtR(r)}</span>
              {:else if column.key === 'flag'}
                {#if position.flag}
                  <EnumBadge render={POSITION_RISK_FLAG[position.flag]} />
                {:else}
                  {DASH}
                {/if}
              {:else if column.key === 'trade'}
                <Button
                  variant="outline"
                  href="/trader/orders/new?symbol={encodeURIComponent(position.symbol)}"
                  data-drawer="Place order"
                >
                  Trade
                </Button>
              {:else}
                {column.value?.(position)}
              {/if}
            {/snippet}
          </DataTable>
        {/if}

        <div class="flex items-center justify-between">
          <Button
            variant="outline"
            disabled={pageStack.length === 0}
            onclick={() => {
              pageToken = pageStack.at(-1) ?? '';
              pageStack = pageStack.slice(0, -1);
            }}
          >
            Previous
          </Button>
          <Button
            variant="outline"
            disabled={!nextPageToken}
            onclick={() => {
              pageStack = [...pageStack, pageToken];
              pageToken = nextPageToken;
            }}
          >
            Next
          </Button>
        </div>
        {#if !accounts.selectedAccountId && accounts.status === 'ready'}
          <p><Badge>No account selected</Badge></p>
        {/if}
      </Card.Content>
    </Card.Root>
  </Page.Grid>
</Page.Root>

<PositionSheet
  position={selected}
  weight={selected ? weight(selected) : 0}
  onClose={() => (selected = null)}
/>
