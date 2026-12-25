<script lang="ts">
  import { ConnectError } from '@connectrpc/connect';
  import { Badge, Card } from '@hom3lab/tenant-kit-ui';
  import { useFundamentals } from '@/lib/client/useFundamentals';
  import StatTile from '@/lib/components/StatTile.svelte';
  import { fmtPct, fmtUsdCompact } from '@/lib/money';
  import { fmtNyDate } from '@/lib/protoTime';

  // A symbol's fundamentals. A symbol without data answers an error, so ANY error reads as "no data":
  // never a zero that was not reported.
  let { symbol }: { symbol: string } = $props();

  const query = useFundamentals(() => symbol);
  const f = $derived(query.data?.fundamentals);
  const ratio = (n: number | undefined) => (n ? n.toFixed(2) : '—');
  const groups = $derived(
    f
      ? [
          {
            name: 'Valuation',
            rows: [
              { label: 'Market cap', value: fmtUsdCompact(f.marketCap) },
              { label: 'P/E', value: ratio(f.peRatio) },
              { label: 'P/B', value: ratio(f.pbRatio) },
              { label: 'EPS', value: ratio(f.eps) },
            ],
          },
          {
            name: 'Quality & risk',
            rows: [
              { label: 'ROE', value: f.roe ? fmtPct(f.roe) : '—' },
              { label: 'Debt/Equity', value: ratio(f.debtToEquity) },
              { label: 'Beta', value: ratio(f.beta) },
              { label: 'Div yield', value: f.dividendYield ? fmtPct(f.dividendYield) : '—' },
            ],
          },
        ]
      : [],
  );
  const footer = $derived(
    [f?.asOf ? `as of ${fmtNyDate(f.asOf)}` : '', f?.source ?? ''].filter(Boolean),
  );
  const MUTED = 'text-(length:--font-size-secondary) text-muted-foreground';
</script>

<Card.Root>
  <Card.Header class="flex-row flex-wrap items-center justify-between gap-3">
    <Card.Title level={2}>Fundamentals</Card.Title>
    {#if f?.stale}<Badge>stale</Badge>{/if}
  </Card.Header>
  <Card.Content class="flex flex-col gap-3">
    {#if query.isPending}
      <p class={MUTED}>Loading fundamentals…</p>
    {:else if query.error}
      <p class={MUTED}>
        No fundamentals data for {symbol}{query.error instanceof ConnectError
          ? ` — ${query.error.rawMessage}`
          : ''}.
      </p>
    {:else}
      {#each groups as group (group.name)}
        <div class="flex flex-col gap-1.5">
          <p class="text-(length:--font-size-meta) font-semibold text-muted-foreground">
            {group.name}
          </p>
          <div
            class="grid grid-cols-2 overflow-hidden rounded-(--radius-input) border sm:grid-cols-4"
          >
            {#each group.rows as row (row.label)}
              <StatTile size="md" label={row.label} value={row.value} />
            {/each}
          </div>
        </div>
      {/each}
      {#if footer.length > 0}
        <p class="text-(length:--font-size-meta) text-muted-foreground">{footer.join(' · ')}</p>
      {/if}
    {/if}
  </Card.Content>
</Card.Root>
