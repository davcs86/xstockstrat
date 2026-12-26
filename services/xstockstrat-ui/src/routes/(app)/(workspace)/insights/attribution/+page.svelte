<script lang="ts">
  import { Alert, Button, Card, Field, Input, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import type { SourceAttribution } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { APP_NAME } from '@/lib/app';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { useSignalAttribution } from '@/lib/client/useSignalAttribution';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import TradingModeToggle from '@/lib/components/insights/TradingModeToggle.svelte';

  // Per-source performance over closed positions, net of fees; the service scopes it to the caller.
  const CSV_HEADER = 'source name,trades,win rate,avg return %,total P&L';

  const accounts = useAccountState();
  let startText = $state('');
  let endText = $state('');
  let sourceId = $state('');
  let copied = $state(false);

  function dateOf(text: string): Date | undefined {
    if (!text) return undefined;
    const date = new Date(text);
    return Number.isNaN(date.getTime()) ? undefined : date;
  }

  const attribution = useSignalAttribution(() => ({
    mode: accounts.resultsMode,
    start: dateOf(startText),
    end: dateOf(endText),
    sourceId,
  }));
  const rows = $derived(attribution.data?.attributions ?? []);

  async function copyCsv() {
    const lines = rows.map((r) =>
      [r.sourceName, r.tradeCount, r.winRate, r.avgReturn, r.totalPnl.toFixed(2)].join(','),
    );
    try {
      await navigator.clipboard.writeText([CSV_HEADER, ...lines].join('\n'));
      copied = true;
      setTimeout(() => (copied = false), 1500);
    } catch {
      // No clipboard here: nothing is copied and nothing is claimed.
    }
  }

  const columns: Column<SourceAttribution>[] = [
    {
      key: 'sourceName',
      header: 'Source',
      value: (r) => r.sourceName,
      sort: (a, b) => a.sourceName.localeCompare(b.sourceName),
    },
    {
      key: 'tradeCount',
      header: 'Trades',
      numeric: true,
      value: (r) => String(r.tradeCount),
      sort: (a, b) => a.tradeCount - b.tradeCount,
    },
    {
      key: 'winRate',
      header: 'Win rate',
      numeric: true,
      value: (r) => `${(r.winRate * 100).toFixed(1)}%`,
      sort: (a, b) => a.winRate - b.winRate,
    },
    {
      key: 'avgReturn',
      header: 'Avg return %',
      numeric: true,
      value: (r) => `${(r.avgReturn * 100).toFixed(2)}%`,
      sort: (a, b) => a.avgReturn - b.avgReturn,
    },
    {
      key: 'totalPnl',
      header: 'Total P&L',
      numeric: true,
      value: (r) => r.totalPnl.toFixed(2),
      sort: (a, b) => a.totalPnl - b.totalPnl,
    },
  ];
</script>

<svelte:head><title>Signal Attribution · {APP_NAME}</title></svelte:head>

<Page.Root data-testid="attribution-page">
  <PageHeader
    title="Signal Attribution"
    description="Per-source trading performance over closed positions — P&L is net of fees (broker regulatory fees pending)."
  >
    {#snippet actions()}
      <Button
        variant="outline"
        disabled={rows.length === 0}
        data-testid="attribution-copy"
        onclick={copyCsv}
      >
        {copied ? 'Copied' : 'Copy to clipboard'}
      </Button>
    {/snippet}
  </PageHeader>

  <TradingModeToggle />

  <div class="flex flex-wrap items-end gap-3">
    <Field label="From">
      {#snippet children(control)}
        <Input {...control} type="date" class="w-44" bind:value={startText} />
      {/snippet}
    </Field>
    <Field label="To">
      {#snippet children(control)}
        <Input {...control} type="date" class="w-44" bind:value={endText} />
      {/snippet}
    </Field>
    <Field label="Source">
      {#snippet children(control)}
        <Input
          {...control}
          class="w-44"
          placeholder="All sources"
          aria-label="Source filter"
          autocomplete="off"
          bind:value={sourceId}
        />
      {/snippet}
    </Field>
  </div>

  <Card.Root>
    <Card.Header><Card.Title level={2}>By signal source</Card.Title></Card.Header>
    <Card.Content>
      {#if !accounts.resultsMode}
        <p class="text-(length:--font-size-secondary) text-muted-foreground">
          The results appear here once a mode is chosen.
        </p>
      {:else if attribution.isLoading}
        <p class="text-(length:--font-size-secondary) text-muted-foreground">
          Loading attribution…
        </p>
      {:else if attribution.error}
        <Alert.Root variant="destructive">
          <Alert.Description>Attribution unavailable</Alert.Description>
        </Alert.Root>
      {:else if rows.length === 0}
        <p class="text-(length:--font-size-secondary) text-muted-foreground">
          No attribution yet. Closed positions with captured signal sources will appear here.
        </p>
      {:else}
        <div data-testid="attribution-table">
          <DataTable
            label="Attribution by signal source"
            {columns}
            {rows}
            key={(r) => r.sourceId}
          />
        </div>
      {/if}
    </Card.Content>
  </Card.Root>
</Page.Root>
