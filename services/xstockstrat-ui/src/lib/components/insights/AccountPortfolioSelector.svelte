<script lang="ts">
  import { Badge, Card, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import { brokerLabel } from '@/lib/brokers';
  import { useAccountPortfolios } from '@/lib/client/useAccountPortfolios';
  import Stat from '@/lib/components/Stat.svelte';
  import { PNL_UNAVAILABLE_LABEL, groupByMode, sumPortfolioTotals } from '@/lib/portfolioTotals';
  import { accountMode } from '@/lib/tradingMode';

  // The insights home's account choice and its portfolio figures; no account means every account,
  // summed per trading mode.
  let { accountId, onAccountChange }: { accountId: string; onAccountChange: (id: string) => void } =
    $props();

  const query = useAccountPortfolios(() => accountId);
  const accounts = $derived(query.data?.accounts ?? []);
  const portfolios = $derived(query.data?.portfolios ?? []);
  const selectedPortfolio = $derived(
    accountId ? portfolios.find((p) => p.accountId === accountId) : undefined,
  );
  const selectedAccount = $derived(
    accountId ? accounts.find((a) => a.id === accountId) : undefined,
  );
  const groups = $derived(
    groupByMode(portfolios).map((group) => ({
      ...group,
      // Realized P&L and fees, the only figures that need to know an offline account, are not shown here.
      totals: sumPortfolioTotals(group.portfolios, () => false),
      positions: group.portfolios.reduce((sum, p) => sum + (p.positions?.length ?? 0), 0),
    })),
  );

  const usd = (value: number) => `$${value.toLocaleString('en-US', { minimumFractionDigits: 2 })}`;
  const signed = (value: number) => `${value >= 0 ? '+' : ''}$${value.toFixed(2)}`;
  const pnlClass = (unavailable: boolean, value: number) =>
    unavailable ? 'text-muted-foreground' : value >= 0 ? 'text-buy' : 'text-destructive';
  const plural = (n: number) => `${n} position${n > 1 ? 's' : ''}`;
</script>

<Card.Root>
  <Card.Header class="flex flex-row flex-wrap items-center justify-between gap-2">
    <Card.Title level={2}>
      {selectedPortfolio ? (selectedAccount?.displayName ?? accountId) : 'All Accounts'}
    </Card.Title>
    {#if selectedPortfolio && selectedAccount}
      <Badge>{brokerLabel(selectedAccount.brokerType)}</Badge>
    {/if}
  </Card.Header>
  <Card.Content class="flex flex-col gap-2">
    <NativeSelect
      aria-label="Account"
      value={accountId}
      onchange={(event) => onAccountChange(event.currentTarget.value)}
    >
      <option value="">All Accounts</option>
      {#each accounts.filter((a) => a.isActive) as account (account.id)}
        <option value={account.id}>
          {account.displayName} · {brokerLabel(account.brokerType)} · {accountMode(account) ===
          'live'
            ? 'Live'
            : 'Paper'}
        </option>
      {/each}
    </NativeSelect>
    {#if query.isLoading}
      <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading portfolio…</p>
    {:else if selectedPortfolio}
      {@const unavailable = selectedPortfolio.offlineStateUnavailable}
      <Stat label="Equity" value={usd(Number(selectedPortfolio.equity))} />
      <Stat label="Cash" value={usd(Number(selectedPortfolio.cash ?? 0))} />
      <Stat
        label="Day P&L"
        value={unavailable ? PNL_UNAVAILABLE_LABEL : signed(Number(selectedPortfolio.dayPnl))}
        valueClass={pnlClass(unavailable, Number(selectedPortfolio.dayPnl))}
      />
      <Stat
        label="Total P&L"
        value={unavailable
          ? PNL_UNAVAILABLE_LABEL
          : `$${Number(selectedPortfolio.totalPnl ?? 0).toFixed(2)}`}
      />
      {#if selectedPortfolio.positions?.length > 0}
        <p class="text-(length:--font-size-meta) text-muted-foreground">
          {plural(selectedPortfolio.positions.length)}
        </p>
      {/if}
    {:else}
      {#each groups as { mode, label, totals, positions } (mode)}
        <section class="flex flex-col gap-2" data-testid="portfolio-group-{mode}">
          <h3 class="font-semibold">{label}</h3>
          <Stat label="Equity" value={usd(totals.equity)} />
          <Stat
            label="Day P&L"
            value={totals.incomplete ? PNL_UNAVAILABLE_LABEL : signed(totals.dayPnl)}
            valueClass={pnlClass(totals.incomplete, totals.dayPnl)}
          />
          {#if positions > 0}
            <p class="text-(length:--font-size-meta) text-muted-foreground">{plural(positions)}</p>
          {/if}
        </section>
      {/each}
    {/if}
  </Card.Content>
</Card.Root>
