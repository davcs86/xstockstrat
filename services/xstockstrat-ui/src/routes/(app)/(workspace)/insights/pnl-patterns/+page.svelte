<script lang="ts">
  import { Alert, Badge, Card, Field, Input, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { FactorType, type PnLPatternFactor } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { APP_NAME } from '@/lib/app';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { usePnLPatterns } from '@/lib/client/usePnLPatterns';
  import TradingModeToggle from '@/lib/components/insights/TradingModeToggle.svelte';

  // The ranked factors (indicator value ranges and signals) that go with a symbol's realized gains and
  // losses, as the service resolved them.
  const accounts = useAccountState();
  let symbol = $state('AAPL');
  const patterns = usePnLPatterns(
    () => symbol,
    () => accounts.resultsMode,
  );
  const sides = $derived([
    {
      title: 'Top positive-contributing factors',
      testId: 'pnl-positive',
      empty: 'No positive factors yet.',
      factors: patterns.data?.positiveFactors ?? [],
    },
    {
      title: 'Top negative-contributing factors',
      testId: 'pnl-negative',
      empty: 'No negative factors yet.',
      factors: patterns.data?.negativeFactors ?? [],
    },
  ]);
</script>

{#snippet factorRow(factor: PnLPatternFactor)}
  {@const isIndicator = factor.factorType === FactorType.INDICATOR}
  {@const positive = factor.avgPnlImpact >= 0}
  <li class="flex items-center justify-between gap-3 py-2" data-testid="pnl-factor-card">
    <div class="min-w-0">
      <div class="flex flex-wrap items-center gap-2">
        <span class="font-mono font-semibold wrap-anywhere">{factor.factorName}</span>
        <Badge class={isIndicator ? 'tone-info' : 'tone-paper'}>
          {isIndicator ? 'Indicator' : 'Signal'}
        </Badge>
      </div>
      <p class="text-(length:--font-size-meta) text-muted-foreground">
        {#if isIndicator}
          {factor.valueRangeLow.toFixed(2)} – {factor.valueRangeHigh.toFixed(2)} ·
        {/if}
        {factor.sampleCount} samples
      </p>
    </div>
    <span
      class={['font-mono tabular-nums', positive ? 'text-buy' : 'text-sell']}
      data-testid="pnl-factor-impact"
    >
      {positive ? '+' : ''}{factor.avgPnlImpact.toFixed(2)}
    </span>
  </li>
{/snippet}

<svelte:head><title>P&amp;L Patterns · {APP_NAME}</title></svelte:head>

<Page.Root data-testid="pnl-patterns-page">
  <PageHeader
    title="P&L Patterns"
    description="Which indicator value-ranges and signals correlate with positive vs negative realized P&L for a symbol."
  />
  <TradingModeToggle />
  <Field label="Symbol" class="max-w-xs">
    {#snippet children(control)}
      <Input
        {...control}
        placeholder="Symbol (e.g. AAPL)"
        autocomplete="off"
        autocapitalize="characters"
        bind:value={() => symbol, (typed) => (symbol = typed.toUpperCase())}
      />
    {/snippet}
  </Field>

  {#if patterns.error}
    <Alert.Root variant="destructive" data-testid="pnl-patterns-error">
      <Alert.Description>Failed to load P&amp;L patterns.</Alert.Description>
    </Alert.Root>
  {/if}

  {#each sides as side, i (side.testId)}
    {@const Column = i === 0 ? Page.Main : Page.Aside}
    <Column>
      <Card.Root>
        <Card.Header><Card.Title level={2}>{side.title}</Card.Title></Card.Header>
        <Card.Content data-testid={side.testId}>
          {#if !accounts.resultsMode}
            <p class="text-(length:--font-size-secondary) text-muted-foreground">
              The factors appear here once a mode is chosen.
            </p>
          {:else if patterns.isLoading}
            <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading…</p>
          {:else if side.factors.length === 0}
            <p class="text-(length:--font-size-secondary) text-muted-foreground">{side.empty}</p>
          {:else}
            <ul role="list" class="divide-y">
              {#each side.factors as factor (`${factor.factorType}-${factor.factorName}-${factor.valueRangeLow}`)}
                {@render factorRow(factor)}
              {/each}
            </ul>
          {/if}
        </Card.Content>
      </Card.Root>
    </Column>
  {/each}

  <Card.Root>
    <Card.Header><Card.Title level={2}>Per-order snapshot timeline</Card.Title></Card.Header>
    <Card.Content>
      <p
        class="text-(length:--font-size-secondary) text-muted-foreground"
        data-testid="pnl-timeline-placeholder"
      >
        A per-order snapshot timeline for the selected symbol will appear here.
      </p>
    </Card.Content>
  </Card.Root>
</Page.Root>
