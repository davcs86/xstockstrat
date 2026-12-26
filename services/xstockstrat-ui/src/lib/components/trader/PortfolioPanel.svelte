<script lang="ts">
  import { Alert, Badge, Card } from '@hom3lab/tenant-kit-ui';
  import { BrokerType } from '@xstockstrat/proto/common/v1/common_pb';
  import type { Portfolio } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import { brokerLabel } from '@/lib/brokers';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { usePortfolios } from '@/lib/client/usePortfolio';
  import Stat from '@/lib/components/Stat.svelte';
  import { fmtPct, fmtSignedUsd, fmtUsd, pnlClass } from '@/lib/money';
  import { PNL_UNAVAILABLE_LABEL, groupByMode, sumPortfolioTotals } from '@/lib/portfolioTotals';

  // The dashboard's portfolio: the selected account's card, or one total per mode and every account's card.
  // Each card it draws is one block of the page's grid.
  const state = useAccountState();
  const selectedId = $derived(state.selectedMode ? state.selectedAccountId : null);
  const query = usePortfolios(() => selectedId);
  const portfolios = $derived(query.data?.portfolios ?? []);
  const accountOf = (accountId: string) => state.accounts.find((a) => a.id === accountId);
  const isOffline = (accountId: string) => accountOf(accountId)?.brokerType === BrokerType.OFFLINE;

  const grossNet = (gross: number, fees: number | undefined) =>
    `${fmtSignedUsd(gross)} (net ${fmtSignedUsd(gross - Number(fees ?? 0))})`;
  const signed = (n: number) => `${n >= 0 ? '+' : ''}$${n.toFixed(2)}`;
</script>

{#snippet unavailable(showTotal: boolean)}
  <Stat label="Day P&L" value={PNL_UNAVAILABLE_LABEL} valueClass="text-muted-foreground" />
  {#if showTotal}
    <Stat label="Total P&L" value={PNL_UNAVAILABLE_LABEL} valueClass="text-muted-foreground" />
  {/if}
  <p class="text-(length:--font-size-secondary) text-muted-foreground">
    Offline P&L temporarily unavailable
  </p>
{/snippet}

{#snippet header(title: string, accountId: string | null)}
  {@const account = accountId ? accountOf(accountId) : undefined}
  <Card.Header class="flex-row flex-wrap items-center justify-between gap-2">
    <Card.Title level={2}>{title}</Card.Title>
    {#if account}<Badge>{brokerLabel(account.brokerType)}</Badge>{/if}
  </Card.Header>
{/snippet}

{#snippet offlineStats(portfolio: Portfolio)}
  {#if portfolio.offlineStateUnavailable}
    {@render unavailable(true)}
  {:else}
    <Stat
      label="Day P&L"
      value="{fmtSignedUsd(portfolio.dayPnl)} ({fmtPct(portfolio.dayPnlPct)})"
      valueClass={pnlClass(portfolio.dayPnl)}
    />
    <Stat
      label="Total P&L"
      value={portfolio.totalPnlPct !== undefined
        ? `${fmtSignedUsd(portfolio.totalPnl)} (${fmtPct(portfolio.totalPnlPct)})`
        : fmtSignedUsd(portfolio.totalPnl)}
      valueClass={pnlClass(portfolio.totalPnl)}
    />
    {#if portfolio.realizedPnl !== undefined}
      <Stat
        label="Realized (since snapshot)"
        value={grossNet(portfolio.realizedPnl, portfolio.feesSinceSnapshot)}
        valueClass={pnlClass(portfolio.realizedPnl)}
      />
    {/if}
    {#if portfolio.realizedPnlLifetime !== undefined}
      <Stat
        label="Realized (lifetime)"
        value={grossNet(portfolio.realizedPnlLifetime, portfolio.feesLifetime)}
        valueClass={pnlClass(portfolio.realizedPnlLifetime)}
      />
    {/if}
    {#if portfolio.feesSinceSnapshot !== undefined}
      <Stat label="Fees (since snapshot)" value={fmtUsd(portfolio.feesSinceSnapshot)} />
    {/if}
    {#if portfolio.feesLifetime !== undefined}
      <Stat label="Fees (lifetime)" value={fmtUsd(portfolio.feesLifetime)} />
    {/if}
  {/if}
{/snippet}

{#if query.isLoading}
  <Card.Root>
    <Card.Content class="text-muted-foreground">Loading portfolio…</Card.Content>
  </Card.Root>
{:else if query.isError || !query.data}
  <Card.Root>
    <Card.Content>
      <Alert.Root variant="destructive">
        <Alert.Description>Portfolio unavailable</Alert.Description>
      </Alert.Root>
    </Card.Content>
  </Card.Root>
{:else if selectedId}
  {@const portfolio = portfolios[0]}
  <Card.Root>
    {@render header(accountOf(selectedId)?.displayName ?? selectedId, selectedId)}
    {#if portfolio}
      <Card.Content class="flex flex-col gap-2">
        <Stat label="Equity" value={fmtUsd(portfolio.equity)} />
        <!-- An offline account has no broker balance: Cash and Buying Power would be a misleading $0. -->
        {#if isOffline(selectedId)}
          {@render offlineStats(portfolio)}
        {:else}
          <Stat label="Cash" value={fmtUsd(portfolio.cash)} />
          <Stat label="Buying Power" value={fmtUsd(portfolio.buyingPower)} />
          <Stat
            label="Day P&L"
            value="{fmtSignedUsd(portfolio.dayPnl)} ({fmtPct(portfolio.dayPnlPct)})"
            valueClass={pnlClass(portfolio.dayPnl)}
          />
          <Stat
            label="Total P&L"
            value={fmtSignedUsd(portfolio.totalPnl)}
            valueClass={pnlClass(portfolio.totalPnl)}
          />
        {/if}
        {#if portfolio.positions.length > 0}
          <p class="mt-2 text-(length:--font-size-meta-sm) font-semibold text-muted-foreground">
            Positions
          </p>
          {#each portfolio.positions as position (position.symbol)}
            <div class="flex justify-between gap-3 text-(length:--font-size-secondary)">
              <span class="font-mono font-semibold">{position.symbol}</span>
              <span class={pnlClass(position.unrealizedPnl)}>
                {signed(Number(position.unrealizedPnl))}
              </span>
            </div>
          {/each}
        {/if}
      </Card.Content>
    {:else}
      <Card.Content class="text-muted-foreground">No portfolio data</Card.Content>
    {/if}
  </Card.Root>
{:else if portfolios.length === 0}
  <Card.Root>
    <Card.Content class="text-muted-foreground">No portfolios available</Card.Content>
  </Card.Root>
{:else}
  {#each groupByMode(portfolios) as group (group.mode)}
    {@const totals = sumPortfolioTotals(group.portfolios, isOffline)}
    <Card.Root data-testid="portfolio-group-{group.mode}">
      {@render header(group.label, null)}
      <Card.Content class="flex flex-col gap-2">
        <Stat label="Equity" value={fmtUsd(totals.equity)} />
        <Stat
          label="Day P&L"
          value={totals.incomplete ? PNL_UNAVAILABLE_LABEL : fmtSignedUsd(totals.dayPnl)}
          valueClass={totals.incomplete ? 'text-muted-foreground' : pnlClass(totals.dayPnl)}
        />
        <Stat
          label="Total P&L"
          value={totals.incomplete ? PNL_UNAVAILABLE_LABEL : fmtSignedUsd(totals.totalPnl)}
          valueClass={totals.incomplete ? 'text-muted-foreground' : pnlClass(totals.totalPnl)}
        />
        {#if group.portfolios.some((p) => isOffline(p.accountId))}
          <Stat
            label="Realized (since snapshot)"
            value={fmtSignedUsd(totals.realizedSince)}
            valueClass={pnlClass(totals.realizedSince)}
          />
          <Stat
            label="Realized (lifetime)"
            value={fmtSignedUsd(totals.realizedLifetime)}
            valueClass={pnlClass(totals.realizedLifetime)}
          />
          <p class="text-(length:--font-size-secondary) text-muted-foreground">
            Offline accounts only
          </p>
        {/if}
      </Card.Content>
    </Card.Root>
  {/each}
  {#each portfolios as portfolio (portfolio.portfolioId || portfolio.accountId)}
    <Card.Root>
      {@render header(
        accountOf(portfolio.accountId)?.displayName ?? portfolio.accountId,
        portfolio.accountId,
      )}
      <Card.Content class="flex flex-col gap-2">
        <Stat label="Equity" value={fmtUsd(portfolio.equity)} />
        {#if portfolio.offlineStateUnavailable}
          {@render unavailable(false)}
        {:else}
          <Stat
            label="Day P&L"
            value={fmtSignedUsd(portfolio.dayPnl)}
            valueClass={pnlClass(portfolio.dayPnl)}
          />
        {/if}
        {#if portfolio.positions.length > 0}
          <p class="text-(length:--font-size-secondary) text-muted-foreground">
            {portfolio.positions.length} position{portfolio.positions.length > 1 ? 's' : ''}
          </p>
        {/if}
      </Card.Content>
    </Card.Root>
  {/each}
{/if}
