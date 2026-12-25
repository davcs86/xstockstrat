<script lang="ts">
  import { EmptyState, Field, Input, Page, PageHeader, Tabs } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { useAssetSymbols } from '@/lib/client/useDataExplorer';
  import SuggestInput from '@/lib/components/SuggestInput.svelte';
  import DataExplorerBars from '@/lib/components/insights/DataExplorerBars.svelte';
  import DataExplorerHistory from '@/lib/components/insights/DataExplorerHistory.svelte';
  import DataExplorerSnapshot from '@/lib/components/insights/DataExplorerSnapshot.svelte';

  // Stored daily bars and point-in-time fundamentals of one symbol, read through the insights BFF.
  const assets = useAssetSymbols();
  let symbol = $state('');
  let typed = $state('');
  let startText = $state('');
  let endText = $state('');
  let tab = $state('ohlcv');
  let fundamentalsTab = $state('snapshot');

  const parseDate = (text: string) => {
    const date = text ? new Date(text) : undefined;
    return date && !Number.isNaN(date.getTime()) ? date : undefined;
  };
  const start = $derived(parseDate(startText));
  const end = $derived(parseDate(endText));

  // The page opens on the first listed symbol, once.
  $effect(() => {
    const first = assets.data?.[0];
    if (symbol || !first) return;
    symbol = first;
    typed = first;
  });

  // Only a listed symbol is looked up: no request goes out for a symbol half typed.
  function type(text: string) {
    typed = text;
    const listed = (assets.data ?? []).find((s) => s === text.trim().toUpperCase());
    if (listed) symbol = listed;
  }
</script>

<svelte:head><title>Data Explorer · {APP_NAME}</title></svelte:head>

<Page.Root width="fluid" data-testid="data-explorer-page">
  <PageHeader
    title="Data Explorer"
    description="Browse stored daily OHLCV bars and point-in-time fundamentals for a symbol."
  />

  <div class="flex flex-wrap items-end gap-3">
    <Field label="Symbol" id="de-symbol">
      {#snippet children(control)}
        <SuggestInput
          {...control}
          placeholder="Symbol"
          options={assets.data ?? []}
          bind:value={() => typed, type}
          onblur={() => (typed = symbol)}
        />
      {/snippet}
    </Field>
    <Field label="From" id="de-start">
      {#snippet children(control)}
        <Input {...control} type="date" bind:value={startText} />
      {/snippet}
    </Field>
    <Field label="To" id="de-end">
      {#snippet children(control)}
        <Input {...control} type="date" bind:value={endText} />
      {/snippet}
    </Field>
  </div>

  {#if !symbol}
    <EmptyState
      title="Select a symbol"
      description="Choose a symbol to load its OHLCV bars and fundamentals."
    />
  {:else}
    <Tabs.Root bind:value={tab}>
      <Tabs.List aria-label="Data">
        <Tabs.Trigger value="ohlcv">OHLCV</Tabs.Trigger>
        <Tabs.Trigger value="fundamentals">Fundamentals</Tabs.Trigger>
      </Tabs.List>
      <Tabs.Content value="ohlcv">
        {#if tab === 'ohlcv'}<DataExplorerBars {symbol} {start} {end} />{/if}
      </Tabs.Content>
      <Tabs.Content value="fundamentals">
        {#if tab === 'fundamentals'}
          <Tabs.Root bind:value={fundamentalsTab}>
            <Tabs.List aria-label="Fundamentals">
              <Tabs.Trigger value="snapshot">Snapshot</Tabs.Trigger>
              <Tabs.Trigger value="historical">Historical</Tabs.Trigger>
            </Tabs.List>
            <Tabs.Content value="snapshot">
              {#if fundamentalsTab === 'snapshot'}<DataExplorerSnapshot {symbol} />{/if}
            </Tabs.Content>
            <Tabs.Content value="historical">
              {#if fundamentalsTab === 'historical'}
                <DataExplorerHistory {symbol} {start} {end} />
              {/if}
            </Tabs.Content>
          </Tabs.Root>
        {/if}
      </Tabs.Content>
    </Tabs.Root>
  {/if}
</Page.Root>
