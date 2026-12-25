<script lang="ts">
  import { Alert, Card } from '@hom3lab/tenant-kit-ui';
  import {
    BarAction,
    type BarDiagnostic,
    type SymbolDiagnostics,
  } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { BAR_ACTION_LABEL, noTradeMessage } from '@/lib/backtestLabels';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';

  // Why a strategy traded or not, bar by bar: per symbol, the no-trade reason and every bar with its
  // indicator values, its warm-up mark, its action and its conviction.
  let { diagnostics }: { diagnostics: SymbolDiagnostics[] } = $props();

  const PAGE = 100;
  const day = (bar: BarDiagnostic) =>
    bar.timestamp === undefined
      ? ''
      : new Date(Number(bar.timestamp.seconds) * 1000).toISOString().slice(0, 10);
  const num = (value: number, digits = 2) => (Number.isFinite(value) ? value.toFixed(digits) : '');
  const actionClass = (action: BarAction) =>
    action === BarAction.ENTER_LONG
      ? 'text-buy'
      : action === BarAction.EXIT_LONG
        ? 'text-destructive'
        : '';

  // A bar's place in its list is its key: two bars may carry one timestamp.
  function placeOf(bars: BarDiagnostic[]) {
    const place = new Map(bars.map((bar, i) => [bar, String(i)]));
    return (bar: BarDiagnostic) => place.get(bar) ?? '';
  }

  // The indicator columns are every key any bar of the symbol carries, in a stable order.
  function columnsFor(sd: SymbolDiagnostics): Column<BarDiagnostic>[] {
    const all = sd.bars.flatMap((bar) => Object.keys(bar.indicators));
    const keys = all.filter((key, i) => all.indexOf(key) === i).sort();
    return [
      { key: 'date', header: 'Date', value: day },
      { key: 'close', header: 'Close', numeric: true, value: (bar) => num(bar.close) },
      { key: 'volume', header: 'Volume', numeric: true, value: (bar) => bar.volume.toString() },
      ...keys.map((key): Column<BarDiagnostic> => ({
        key: `indicator:${key}`,
        header: key,
        numeric: true,
        value: (bar) => (key in bar.indicators ? num(bar.indicators[key], 3) : ''),
      })),
      { key: 'warm', header: 'Warm', value: (bar) => (bar.warmup ? '✓' : '') },
      { key: 'action', header: 'Action' },
      { key: 'conviction', header: 'Conv.', numeric: true, value: (bar) => num(bar.conviction) },
    ];
  }
</script>

{#if diagnostics.length > 0}
  <Card.Root class="col-span-full">
    <Card.Header><Card.Title level={2}>Debug — day by day</Card.Title></Card.Header>
    <Card.Content class="flex flex-col gap-6">
      {#each diagnostics as sd (sd.symbol)}
        {@const message = noTradeMessage(sd.noTradeReason, sd.fundamentalsGap)}
        <div class="flex flex-col gap-2">
          <p class="flex flex-wrap items-baseline gap-x-3">
            <span class="font-mono text-(length:--font-size-secondary) font-semibold">
              {sd.symbol}
            </span>
            <span class="text-(length:--font-size-meta) text-muted-foreground">
              {sd.barsTotal} bars · {sd.warmupBars} warm-up
            </span>
          </p>
          {#if message}
            <Alert.Root data-testid="no-trade-reason">
              <Alert.Description>{message}</Alert.Description>
            </Alert.Root>
          {/if}
          <div data-testid="diagnostics-table">
            <DataTable
              label="Bars of {sd.symbol}"
              columns={columnsFor(sd)}
              rows={sd.bars}
              key={placeOf(sd.bars)}
              pageSize={PAGE}
              newer="Earlier bars"
              older="Later bars"
              empty="No bars."
              rowAttrs={(bar) => ({ class: bar.warmup ? 'text-muted-foreground' : undefined })}
            >
              {#snippet cell(bar, column)}
                {#if column.key === 'action'}
                  <span class={actionClass(bar.action)}>{BAR_ACTION_LABEL[bar.action]}</span>
                {:else}
                  {column.value?.(bar)}
                {/if}
              {/snippet}
            </DataTable>
          </div>
        </div>
      {/each}
    </Card.Content>
  </Card.Root>
{/if}
