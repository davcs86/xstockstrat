<script lang="ts">
  import { Badge, Card, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import { brokerLabel } from '@/lib/brokers';
  import { useAccountPortfolios } from '@/lib/client/useAccountPortfolios';
  import Stat from '@/lib/components/Stat.svelte';
  import { PNL_UNAVAILABLE_LABEL } from '@/lib/portfolioTotals';

  // The insights home's account choice and its portfolio figures; no account means every account, summed.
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
  // An offline account whose state is unavailable has no P&L to add.
  const all = $derived({
    equity: portfolios.reduce((sum, p) => sum + Number(p.equity ?? 0), 0),
    dayPnl: portfolios.reduce(
      (sum, p) => sum + (p.offlineStateUnavailable ? 0 : Number(p.dayPnl ?? 0)),
      0,
    ),
    incomplete: portfolios.some((p) => p.offlineStateUnavailable),
    positions: portfolios.reduce((sum, p) => sum + (p.positions?.length ?? 0), 0),
  });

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
          {account.displayName} · {brokerLabel(account.brokerType)}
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
      <Stat label="Total Equity" value={usd(all.equity)} />
      <Stat
        label="Day P&L"
        value={all.incomplete ? PNL_UNAVAILABLE_LABEL : signed(all.dayPnl)}
        valueClass={pnlClass(all.incomplete, all.dayPnl)}
      />
      {#if all.positions > 0}
        <p class="text-(length:--font-size-meta) text-muted-foreground">
          {plural(all.positions)} across all accounts
        </p>
      {/if}
    {/if}
  </Card.Content>
</Card.Root>
