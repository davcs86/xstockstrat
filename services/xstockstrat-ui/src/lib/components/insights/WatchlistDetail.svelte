<script lang="ts">
  import { AlertDialog, Button, Card, NativeSelect } from '@hom3lab/tenant-kit-ui';
  import Pencil from '@lucide/svelte/icons/pencil';
  import Search from '@lucide/svelte/icons/search';
  import Trash2 from '@lucide/svelte/icons/trash-2';
  import type { Watchlist } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import { BASE_PATH_INSIGHTS } from '@/lib/basepath';
  import { useStrategyDefinitions } from '@/lib/client/useStrategyDefinitions';
  import { watchlistRefusals } from '@/lib/client/watchlistRefusals.svelte';
  import {
    UNBOUND,
    toApiStrategyId,
    useRemoveWatchlistSymbols,
    useUpdateWatchlistBinding,
    useUpdateWatchlistBindings,
  } from '@/lib/client/useWatchlists';
  import RefusedSymbolsNotice from './RefusedSymbolsNotice.svelte';
  import WatchlistReadiness, { type Binding } from './WatchlistReadiness.svelte';

  // The selected watchlist: its symbols with their strategies and readiness. The page builds it again for
  // each watchlist, so a selection or a refusal never carries over to another one.
  let {
    watchlist,
    disabled = false,
    onDelete,
  }: {
    watchlist: Watchlist;
    /** A write of this watchlist made elsewhere (a sheet) is still settling. */
    disabled?: boolean;
    onDelete: (watchlistId: string) => void;
  } = $props();

  const removeSymbols = useRemoveWatchlistSymbols();
  const updateBinding = useUpdateWatchlistBinding();
  const updateBindings = useUpdateWatchlistBindings();
  const definitions = useStrategyDefinitions();
  const strategies = $derived(definitions.data?.definitions ?? []);
  // Only a live strategy is offered for a new binding.
  const liveStrategies = $derived(strategies.filter((s) => s.liveEnabled));

  let selected = $state.raw(new Set<string>());
  let bulkStrategyId = $state(UNBOUND);
  let confirmDelete = $state(false);

  // One write at a time in this pane.
  const busy = $derived(
    disabled || removeSymbols.isPending || updateBinding.isPending || updateBindings.isPending,
  );

  const base = $derived(`${BASE_PATH_INSIGHTS}/watchlists/${watchlist.watchlistId}`);
  // The bindings are authoritative; an old list has only the flat mirror, read as unbound. One row a symbol.
  const bindings = $derived.by((): Binding[] => {
    const raw: Binding[] = watchlist.bindings.length
      ? watchlist.bindings
      : watchlist.symbols.map((symbol) => ({ symbol, strategyId: '' }));
    return [...new Map(raw.map((b) => [b.symbol, b])).values()];
  });
  const defaultStrategy = $derived(
    liveStrategies.find((s) => s.strategyId === watchlist.defaultStrategyId)?.displayName ||
      watchlist.defaultStrategyId ||
      'None',
  );

  $effect(() => () => watchlistRefusals.clear());

  const clearSelection = () => (selected = new Set());
</script>

<Card.Root>
  <Card.Header class="flex-row flex-wrap items-start justify-between gap-2">
    <div class="min-w-0">
      <div class="flex items-center gap-1">
        <Card.Title level={2}>{watchlist.name}</Card.Title>
        <Button
          variant="ghost"
          size="icon"
          href="{base}/rename"
          data-drawer="Rename watchlist"
          aria-label="Rename {watchlist.name}"
          title="Rename {watchlist.name}"
          disabled={busy}
        >
          <Pencil aria-hidden="true" />
        </Button>
      </div>
      {#if watchlist.description}<Card.Description>{watchlist.description}</Card.Description>{/if}
      <p class="text-(length:--font-size-meta) text-muted-foreground">{bindings.length} symbols</p>
    </div>
    <div class="flex max-w-full flex-wrap items-center gap-2 *:max-w-full *:whitespace-normal">
      <Button
        variant="outline"
        href="{BASE_PATH_INSIGHTS}/screener"
        data-testid="build-from-screener"
      >
        <Search aria-hidden="true" />
        Build from screener
      </Button>
      <!-- A system-managed signals watchlist cannot be deleted, so it is not offered. -->
      {#if !watchlist.systemManaged}
        <Button
          variant="outline"
          size="icon"
          aria-label="Delete {watchlist.name}"
          title="Delete {watchlist.name}"
          onclick={() => (confirmDelete = true)}
        >
          <Trash2 aria-hidden="true" />
        </Button>
      {/if}
    </div>
  </Card.Header>

  <Card.Content class="flex flex-col gap-3">
    {#if bindings.length === 0}
      <p class="text-(length:--font-size-secondary) text-muted-foreground">No symbols</p>
    {/if}

    <div
      class="flex flex-wrap items-center gap-x-4 gap-y-2 *:max-w-full [&_[data-slot=button]]:whitespace-normal"
    >
      <Button variant="outline" href="{base}/symbols/new" data-drawer="Add symbols" disabled={busy}>
        Add symbols
      </Button>
      <!-- The default is given to new bare symbols when they are added. -->
      <div
        class="flex flex-wrap items-center gap-x-2 text-(length:--font-size-secondary)"
        data-testid="default-strategy-control"
      >
        <span class="text-muted-foreground">Default strategy for new symbols:</span>
        <span class="font-semibold">{defaultStrategy}</span>
        <Button
          variant="ghost"
          href="{base}/default-strategy"
          data-drawer="Default strategy"
          disabled={busy}
        >
          Change<span class="sr-only"> the default strategy</span>
        </Button>
      </div>
    </div>
    <RefusedSymbolsNotice refused={watchlistRefusals.of(watchlist.watchlistId)} />

    {#if selected.size > 0}
      <div
        class="flex flex-wrap items-center gap-2 rounded-(--radius-control) border bg-muted px-3 py-2 *:max-w-full [&_[data-slot=button]]:max-w-full [&_[data-slot=button]]:whitespace-normal"
        data-testid="bulk-action-bar"
      >
        <span
          class="text-(length:--font-size-secondary) text-muted-foreground"
          data-testid="bulk-selection-count"
        >
          {selected.size} selected
        </span>
        <Button
          variant="outline"
          disabled={busy}
          data-testid="bulk-remove"
          onclick={() =>
            removeSymbols.mutate(
              { watchlistId: watchlist.watchlistId, symbols: [...selected] },
              { onSuccess: clearSelection },
            )}
        >
          Remove selected
        </Button>
        <div class="ml-auto flex min-w-0 flex-wrap items-center gap-2 *:max-w-full">
          <NativeSelect
            aria-label="Strategy for selected symbols"
            disabled={busy}
            bind:value={bulkStrategyId}
          >
            <option value={UNBOUND}>Unbound</option>
            {#each liveStrategies as s (s.strategyId)}
              <option value={s.strategyId}>{s.displayName || s.strategyId}</option>
            {/each}
          </NativeSelect>
          <Button
            variant="outline"
            disabled={busy}
            data-testid="bulk-apply-strategy"
            onclick={() =>
              updateBindings.mutate(
                {
                  watchlistId: watchlist.watchlistId,
                  symbols: [...selected],
                  strategyId: toApiStrategyId(bulkStrategyId),
                },
                { onSuccess: clearSelection },
              )}
          >
            Apply strategy
          </Button>
        </div>
      </div>
    {/if}

    <WatchlistReadiness
      watchlistId={watchlist.watchlistId}
      {bindings}
      {strategies}
      {selected}
      onSelectionChange={(next) => (selected = next)}
      onRemoveSymbol={(symbol) =>
        removeSymbols.mutate({ watchlistId: watchlist.watchlistId, symbols: [symbol] })}
      onRebindSymbol={(symbol, strategyId) =>
        updateBinding.mutate({ watchlistId: watchlist.watchlistId, symbol, strategyId })}
      disabled={busy}
    />
  </Card.Content>
</Card.Root>

<AlertDialog.Root bind:open={confirmDelete}>
  <AlertDialog.Content>
    <AlertDialog.Header>
      <AlertDialog.Title>Delete watchlist</AlertDialog.Title>
      <AlertDialog.Description>
        Delete watchlist "{watchlist.name}"? This cannot be undone.
      </AlertDialog.Description>
    </AlertDialog.Header>
    <AlertDialog.Footer>
      <AlertDialog.Action
        variant="destructive"
        onclick={() => {
          confirmDelete = false;
          onDelete(watchlist.watchlistId);
        }}
      >
        Confirm
      </AlertDialog.Action>
      <AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
    </AlertDialog.Footer>
  </AlertDialog.Content>
</AlertDialog.Root>
