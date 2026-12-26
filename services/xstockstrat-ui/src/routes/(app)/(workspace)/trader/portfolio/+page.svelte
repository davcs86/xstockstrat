<script lang="ts">
  import { Alert, Badge, Button, Card, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { BrokerType } from '@xstockstrat/proto/common/v1/common_pb';
  import type { Position } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import { APP_NAME } from '@/lib/app';
  import { brokerLabel } from '@/lib/brokers';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { usePortfolios, usePositions } from '@/lib/client/usePortfolio';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import StatTile from '@/lib/components/StatTile.svelte';
  import AccountNotice from '@/lib/components/trader/AccountNotice.svelte';
  import { errMessage } from '@/lib/errMessage';
  import { fmtPct, fmtSignedUsd, fmtUsd, pnlClass } from '@/lib/money';
  import { PNL_UNAVAILABLE_LABEL, groupByMode, sumPortfolioTotals } from '@/lib/portfolioTotals';

  // A read-only mirror of what the brokers report: every account's balances, and the selected account's
  // positions. The brokers own the ledger and the P&L; nothing here writes to it.
  const EXPORT_DAYS = 90;
  const accounts = useAccountState();
  const portfoliosQuery = usePortfolios(() => null);
  const portfolios = $derived(portfoliosQuery.data?.portfolios ?? []);
  const positionsQuery = usePositions(() => ({
    mode: accounts.selectedMode,
    selectedAccountId: accounts.selectedAccountId,
  }));
  const positions = $derived(positionsQuery.data?.positions ?? []);

  const accountOf = (accountId: string) => accounts.accounts.find((a) => a.id === accountId);
  const accountName = (accountId: string) => accountOf(accountId)?.displayName ?? accountId;
  const isOffline = (accountId: string) => accountOf(accountId)?.brokerType === BrokerType.OFFLINE;
  const tone = (n: number) => (n >= 0 ? 'gain' : 'loss');

  const byNumber =
    (read: (p: Position) => number) =>
    (a: Position, b: Position): number =>
      Number(read(a) ?? 0) - Number(read(b) ?? 0);
  const columns: Column<Position>[] = [
    { key: 'symbol', header: 'Symbol', sort: (a, b) => a.symbol.localeCompare(b.symbol) },
    { key: 'account', header: 'Account', value: (p) => accountName(p.accountId) },
    {
      key: 'qty',
      header: 'Qty',
      numeric: true,
      value: (p) => String(p.qty),
      sort: byNumber((p) => p.qty),
    },
    {
      key: 'avgCost',
      header: 'Avg cost',
      numeric: true,
      value: (p) => fmtUsd(p.avgEntryPrice),
      sort: byNumber((p) => p.avgEntryPrice),
    },
    {
      key: 'marketValue',
      header: 'Mkt value',
      numeric: true,
      value: (p) => fmtUsd(p.marketValue),
      sort: byNumber((p) => p.marketValue),
    },
    {
      key: 'unrealized',
      header: 'Unrealized',
      numeric: true,
      sort: byNumber((p) => p.unrealizedPnl),
    },
    { key: 'dayPnl', header: 'Day P&L', numeric: true, sort: byNumber((p) => p.dayPnl) },
  ];

  let exportError = $state<string | null>(null);

  // Through fetch, not a plain link, so an expired session is refreshed first; the blob feeds a download.
  async function exportEvents() {
    exportError = null;
    try {
      const end = new Date();
      const start = new Date(end.getTime() - EXPORT_DAYS * 24 * 60 * 60 * 1000);
      const qs = new URLSearchParams({ start: start.toISOString(), end: end.toISOString() });
      const res = await fetch(`/trader/api/ledger/export?${qs.toString()}`);
      if (!res.ok) {
        exportError = `Export failed (HTTP ${res.status})`;
        return;
      }
      const url = URL.createObjectURL(await res.blob());
      const link = document.createElement('a');
      link.href = url;
      link.download = 'ledger-events.ndjson';
      document.body.appendChild(link);
      link.click();
      link.remove();
      URL.revokeObjectURL(url);
    } catch (error) {
      exportError = `Export failed: ${errMessage(error)}`;
    }
  }
</script>

<svelte:head><title>Portfolio · {APP_NAME}</title></svelte:head>

{#snippet figure(label: string, value: string, valueClass?: string)}
  <div class="flex min-w-0 flex-col">
    <dt class="text-(length:--font-size-meta-sm) font-semibold text-muted-foreground">{label}</dt>
    <dd class={['wrap-anywhere tabular-nums', valueClass]}>{value}</dd>
  </div>
{/snippet}

<Page.Root width="fluid">
  <PageHeader
    title="Portfolio"
    description="A read-only mirror of what your brokers report — the broker owns the ledger and the P&L."
  >
    {#snippet actions()}
      <Button variant="outline" onclick={exportEvents}>Export events</Button>
      <Button variant="outline" href="/trader/positions">See risk in Exposure →</Button>
    {/snippet}
  </PageHeader>

  {#if exportError}
    <Alert.Root variant="destructive">
      <Alert.Description>{exportError}</Alert.Description>
    </Alert.Root>
  {/if}
  {#if portfoliosQuery.isLoading}
    <p class="text-muted-foreground">Loading portfolio…</p>
  {:else if portfoliosQuery.isError}
    <Alert.Root variant="destructive">
      <Alert.Description>Portfolio unavailable</Alert.Description>
    </Alert.Root>
  {:else if portfolios.length > 0}
    <Page.Grid>
      {#each groupByMode(portfolios) as group (group.mode)}
        {@const totals = sumPortfolioTotals(group.portfolios, isOffline)}
        {@const cashPct = totals.equity ? totals.cash / totals.equity : 0}
        <Card.Root class="col-span-full" data-testid="portfolio-group-{group.mode}">
          <Card.Header><Card.Title level={2}>{group.label}</Card.Title></Card.Header>
          <Card.Content class="grid grid-cols-2 md:grid-cols-5">
            <StatTile
              label="Equity"
              value={fmtUsd(totals.equity)}
              sub="{group.portfolios.length} account{group.portfolios.length === 1 ? '' : 's'}"
            />
            <StatTile
              label="Cash"
              value={fmtUsd(totals.cash)}
              sub="{(cashPct * 100).toFixed(0)}% of equity"
            />
            <StatTile label="Buying power" value={fmtUsd(totals.buyingPower)} />
            <StatTile
              label="Day P&L"
              value={totals.incomplete ? PNL_UNAVAILABLE_LABEL : fmtSignedUsd(totals.dayPnl)}
              tone={totals.incomplete ? undefined : tone(totals.dayPnl)}
            />
            <StatTile
              label="Total P&L"
              value={totals.incomplete ? PNL_UNAVAILABLE_LABEL : fmtSignedUsd(totals.totalPnl)}
              tone={totals.incomplete ? undefined : tone(totals.totalPnl)}
              sub="open + realized"
            />
          </Card.Content>
        </Card.Root>
      {/each}

      {#each portfolios as portfolio (portfolio.portfolioId || portfolio.accountId)}
        {@const account = accountOf(portfolio.accountId)}
        {@const unavailable = portfolio.offlineStateUnavailable}
        <Card.Root>
          <Card.Header class="flex-row flex-wrap items-center justify-between gap-2">
            <Card.Title level={2}>{accountName(portfolio.accountId)}</Card.Title>
            {#if account}<Badge>{brokerLabel(account.brokerType)}</Badge>{/if}
          </Card.Header>
          <Card.Content>
            <dl class="grid grid-cols-2 gap-x-6 gap-y-2">
              {@render figure('Equity', fmtUsd(portfolio.equity))}
              <!-- An offline account has no broker balance: these would be a misleading $0. -->
              {#if !isOffline(portfolio.accountId)}
                {@render figure('Cash', fmtUsd(portfolio.cash))}
                {@render figure(
                  'Buying power',
                  portfolio.buyingPower ? fmtUsd(portfolio.buyingPower) : '—',
                )}
              {/if}
              {@render figure(
                'Day P&L',
                unavailable
                  ? PNL_UNAVAILABLE_LABEL
                  : `${fmtSignedUsd(portfolio.dayPnl)} (${fmtPct(portfolio.dayPnlPct)})`,
                unavailable ? 'text-muted-foreground' : pnlClass(portfolio.dayPnl),
              )}
              {@render figure(
                'Total P&L',
                unavailable
                  ? PNL_UNAVAILABLE_LABEL
                  : portfolio.totalPnlPct !== undefined
                    ? `${fmtSignedUsd(portfolio.totalPnl)} (${fmtPct(portfolio.totalPnlPct)})`
                    : fmtSignedUsd(portfolio.totalPnl),
                unavailable ? 'text-muted-foreground' : pnlClass(portfolio.totalPnl),
              )}
              {@render figure(
                'Positions',
                portfolio.positions.length > 0
                  ? `${portfolio.positions.length} open`
                  : 'flat today',
              )}
            </dl>
          </Card.Content>
        </Card.Root>
      {/each}

      <Card.Root class="col-span-full">
        <Card.Header>
          <Card.Title level={2}>Positions · reported by broker</Card.Title>
        </Card.Header>
        <Card.Content>
          {#if !accounts.selectedMode}
            <AccountNotice what="positions" />
          {:else if positions.length === 0}
            <p class="text-muted-foreground">No open positions in the selected account.</p>
          {:else}
            <DataTable
              label="Positions reported by broker"
              {columns}
              rows={positions}
              key={(p) => `${p.accountId}-${p.symbol}`}
            >
              {#snippet cell(position, column)}
                {#if column.key === 'symbol'}
                  <a
                    href="/trader/positions/{encodeURIComponent(position.symbol)}"
                    class="inline-flex min-h-11 min-w-11 items-center font-mono font-semibold text-primary-ink hover:underline"
                  >
                    {position.symbol}
                  </a>
                {:else if column.key === 'unrealized'}
                  <span class={pnlClass(position.unrealizedPnl)}>
                    {fmtSignedUsd(position.unrealizedPnl)}
                  </span>
                {:else if column.key === 'dayPnl'}
                  {#if position.offlineStateUnavailable}
                    <span class="text-muted-foreground">{PNL_UNAVAILABLE_LABEL}</span>
                  {:else}
                    <span class={pnlClass(position.dayPnl)}>{fmtSignedUsd(position.dayPnl)}</span>
                  {/if}
                {:else}
                  {column.value?.(position)}
                {/if}
              {/snippet}
            </DataTable>
          {/if}
        </Card.Content>
      </Card.Root>
    </Page.Grid>
  {/if}

  <p
    class="text-(length:--font-size-secondary) text-muted-foreground"
    data-testid="ledger-disclaimer"
  >
    Balances refresh every 10s from the broker · xstockstrat never writes to the ledger — the broker
    is the source of truth for positions and P&L.
  </p>
</Page.Root>
