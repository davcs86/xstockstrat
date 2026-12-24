<script lang="ts">
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { useOpportunities } from '@/lib/client/useOpportunities';
  import { usePortfolio } from '@/lib/client/usePortfolio';
  import { fmtUsd } from '@/lib/money';
  import { riskReward, suggestedShares } from '@/lib/orderSizing';
  import OrderTicket from './OrderTicket.svelte';

  // The symbol page's ticket (design 391 §4): the signal's levels and its confidence are read again here from
  // the symbol's own opportunity rows, never carried in the address.
  let { symbol, back }: { symbol: string; back: string } = $props();

  const accounts = useAccountState();
  const opportunities = useOpportunities(() => ({ symbol }));
  const portfolio = usePortfolio(() => ({
    mode: accounts.environmentMode,
    selectedAccountId: accounts.selectedAccountId,
  }));
  const rows = $derived(
    (opportunities.data?.pages.flatMap((p) => p.opportunities) ?? []).filter(
      (o) => o.symbol === symbol,
    ),
  );
  const signal = $derived(rows[0]);
  // The raw signal confidence, never the ordinal conviction; none (held, off the queue) keeps quantity required.
  const signalConfidence = $derived(
    rows
      .map((o) => o.signalConfidence)
      .find((c): c is number => typeof c === 'number' && Number.isFinite(c) && c >= 0 && c <= 1),
  );
  // Shown only: neither figure is sent with the order.
  const rr = $derived(riskReward(signal?.livePrice, signal?.stopPrice, signal?.targetPrice));
  const suggested = $derived(
    suggestedShares(Number(portfolio.data?.buyingPower ?? 0), signal?.livePrice, signal?.stopPrice),
  );
</script>

{#snippet level(label: string, value: string, testId?: string)}
  <div class="flex flex-col">
    <dt class="text-(length:--font-size-meta) text-muted-foreground">{label}</dt>
    <dd class="font-mono tabular-nums" data-testid={testId}>{value}</dd>
  </div>
{/snippet}

{#if rr}
  <dl
    class="mb-3.5 flex flex-wrap gap-x-6 gap-y-2 text-(length:--font-size-secondary)"
    data-testid="rr-sizing"
  >
    {@render level('Entry', fmtUsd(signal?.livePrice))}
    {@render level('Stop', fmtUsd(signal?.stopPrice))}
    {@render level('Target', fmtUsd(signal?.targetPrice))}
    {@render level('R:R', rr.ratioLabel, 'rr-ratio')}
    {#if suggested > 0}
      {@render level('Suggested shares', String(suggested), 'suggested-shares')}
    {/if}
  </dl>
{/if}
<OrderTicket {symbol} locked allowOfflineRecord={false} {signalConfidence} {back} />
