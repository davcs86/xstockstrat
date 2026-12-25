<script lang="ts" module>
  import {
    ConditionState,
    ReadinessState,
    type SymbolReadiness,
  } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import type { DelistedState } from '@xstockstrat/proto/common/v1/common_pb';
  import { readinessState } from '@/lib/readinessRollup';

  export type Binding = {
    symbol: string;
    strategyId: string;
    source?: number;
    delisted?: DelistedState;
  };
  export type StrategyChoice = { strategyId: string; displayName?: string; liveEnabled: boolean };

  /** The first condition that does not pass yet: what holds the signal back. */
  function blockingCondition(r: SymbolReadiness): string {
    const c = r.conditions.find((x) => x.state !== ConditionState.PASS);
    return c ? `${c.refName} ${c.fn} ${c.threshold.toFixed(2)}` : '—';
  }

  /** A row's state in words, from `readinessState`, so the words always agree with the cue's icon. */
  function stateLabel(r: SymbolReadiness): string {
    const state = readinessState(r);
    if (state === 'watching') return `${r.totalConditions - r.passingConditions} away`;
    if (state === 'nodata') return 'no data';
    if (state === 'unreadable') return 'formula not readable';
    return state;
  }

  // The server's keyset order: symbol, then strategy id, both ascending.
  function comparePairs(a: Binding, b: Binding): number {
    if (a.symbol !== b.symbol) return a.symbol < b.symbol ? -1 : 1;
    if (a.strategyId === b.strategyId) return 0;
    return a.strategyId < b.strategyId ? -1 : 1;
  }
</script>

<script lang="ts">
  import { Alert, Badge, Button, Checkbox, NativeSelect, Progress } from '@hom3lab/tenant-kit-ui';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import X from '@lucide/svelte/icons/x';
  import { WatchlistEntrySource } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import { useQueueMembership } from '@/lib/client/useOpportunities';
  import {
    WATCHLIST_READINESS_PAGE_SIZE,
    decodePairToken,
    readinessRowKey,
    readinessRowMap,
    useWatchlistReadiness,
  } from '@/lib/client/useWatchlistReadiness';
  import { UNBOUND, toApiStrategyId } from '@/lib/client/useWatchlists';
  import EnumBadge from '@/lib/components/EnumBadge.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import { delistedMarker } from '@/lib/opportunityShared';
  import { IN_QUEUE_CUE, READINESS_BAR, READINESS_CUE } from '@/lib/readinessCue';
  import { isFiring, rollupReadiness } from '@/lib/readinessRollup';

  // A watchlist's rows, drawn at once from its bindings; one page-bounded GetWatchlistReadiness call then
  // gives each bound row its verdict. Bound rows page as the server pages them; unbound ones follow, unpaged.
  let {
    watchlistId,
    bindings,
    strategies,
    selected,
    onSelectionChange,
    onRemoveSymbol,
    onRebindSymbol,
    disabled = false,
  }: {
    watchlistId: string;
    bindings: Binding[];
    strategies: StrategyChoice[];
    selected: Set<string>;
    onSelectionChange: (next: Set<string>) => void;
    onRemoveSymbol: (symbol: string) => void;
    onRebindSymbol: (symbol: string, strategyId: string) => void;
    disabled?: boolean;
  } = $props();

  let pageToken = $state('');
  let pageStack = $state<string[]>([]);

  const bound = $derived(bindings.filter((b) => b.strategyId).sort(comparePairs));
  const unbound = $derived(bindings.filter((b) => !b.strategyId));
  // This page of the bound pairs, cut where the server's cursor cut it.
  const afterCursor = $derived.by(() => {
    const cursor = decodePairToken(pageToken);
    return cursor
      ? bound.filter((b) => comparePairs(b, { symbol: cursor[0], strategyId: cursor[1] }) > 0)
      : bound;
  });
  const pageBound = $derived(afterCursor.slice(0, WATCHLIST_READINESS_PAGE_SIZE));
  // A delisted row stays on its page (the server's cursor covers it) but is never polled or counted.
  const readable = $derived(pageBound.filter((b) => !b.delisted));

  const readiness = useWatchlistReadiness(() => ({
    watchlistId,
    pageToken,
    pagePairs: readable.map((b) => ({ symbol: b.symbol, strategyId: b.strategyId })),
    morePages: afterCursor.length > pageBound.length,
  }));
  const membership = useQueueMembership(() => bound.length > 0);
  const inQueue = $derived(new Set(membership.data));
  const byPair = $derived(readinessRowMap(readiness.data?.rows));
  const nextToken = $derived(readiness.data?.page?.nextPageToken ?? '');

  const counts = $derived(
    rollupReadiness(
      readable
        .map((b) => byPair.get(readinessRowKey(b.symbol, b.strategyId)))
        .filter((row) => row?.state === ReadinessState.RESOLVED)
        .flatMap((row) => (row?.readiness ? [row.readiness] : [])),
      readable.map((b) => b.symbol.toUpperCase()),
    ),
  );

  const shownSymbols = $derived([...pageBound, ...unbound].map((b) => b.symbol));
  const allSelected = $derived(
    shownSymbols.length > 0 && shownSymbols.every((s) => selected.has(s)),
  );

  function toggle(symbol: string) {
    onSelectionChange(
      new Set(
        selected.has(symbol) ? [...selected].filter((s) => s !== symbol) : [...selected, symbol],
      ),
    );
  }

  function goNext() {
    if (!nextToken) return;
    pageStack = [...pageStack, pageToken];
    pageToken = nextToken;
  }
  function goPrevious() {
    if (pageStack.length === 0) return;
    pageToken = pageStack[pageStack.length - 1];
    pageStack = pageStack.slice(0, -1);
  }

  // Live strategies, and the row's own one when it is no longer live, so its binding does not seem gone.
  function choicesFor(strategyId: string): StrategyChoice[] {
    const live = strategies.filter((s) => s.liveEnabled);
    return !strategyId || live.some((s) => s.strategyId === strategyId)
      ? live
      : [...live, ...strategies.filter((s) => s.strategyId === strategyId)];
  }
</script>

{#snippet symbolBox(b: Binding)}
  <Checkbox
    checked={selected.has(b.symbol)}
    onchange={() => toggle(b.symbol)}
    {disabled}
    data-testid="select-{b.symbol}"
  >
    <span class="sr-only">Select</span>
    <span class="font-mono font-semibold">{b.symbol}</span>
  </Checkbox>
  {#if b.source === WatchlistEntrySource.SIGNAL}
    <Badge class="tone-info" data-testid="signal-source-badge">Signal</Badge>
  {/if}
{/snippet}

{#snippet delistedNote(b: Binding)}
  {@const marker = delistedMarker(b.delisted)}
  {#if marker}
    {@const detail = marker.date ? `${marker.text} · since ${marker.date}` : marker.text}
    <span
      class="flex min-w-0 flex-1 basis-40 flex-wrap items-center gap-2 text-muted-foreground"
      role="note"
      aria-label="{b.symbol} delisted: {detail}"
    >
      <Badge class="tone-warning" data-testid="delisted-badge-{b.symbol}">Delisted</Badge>
      <span class="min-w-0 wrap-anywhere" data-testid="delisted-detail-{b.symbol}">{detail}</span>
    </span>
  {/if}
{/snippet}

{#snippet rowControls(b: Binding)}
  <div class="ml-auto flex max-w-full min-w-0 items-center gap-2 *:first:min-w-0">
    <!-- The stored binding is what shows: a choice is written, and the select follows the answer. -->
    <NativeSelect
      aria-label="Strategy for {b.symbol}"
      value={b.strategyId || UNBOUND}
      {disabled}
      onchange={(event) => {
        const chosen = event.currentTarget.value;
        event.currentTarget.value = b.strategyId || UNBOUND;
        onRebindSymbol(b.symbol, toApiStrategyId(chosen));
      }}
    >
      <option value={UNBOUND}>Unbound</option>
      {#each choicesFor(b.strategyId) as s (s.strategyId)}
        <option value={s.strategyId}>
          {s.displayName || s.strategyId}{s.liveEnabled ? '' : ' (non-live)'}
        </option>
      {/each}
    </NativeSelect>
    <Button
      variant="ghost"
      size="icon"
      aria-label="Remove {b.symbol}"
      title="Remove {b.symbol}"
      {disabled}
      onclick={() => onRemoveSymbol(b.symbol)}
    >
      <X aria-hidden="true" />
    </Button>
  </div>
{/snippet}

{#if bindings.length > 0}
  <div class="flex flex-col gap-2 border-t pt-3" data-testid="watchlist-readiness">
    <div
      class="flex flex-wrap items-center gap-x-3 text-(length:--font-size-meta) text-muted-foreground"
    >
      <Checkbox
        checked={allSelected}
        onchange={() => onSelectionChange(allSelected ? new Set() : new Set(shownSymbols))}
        {disabled}
        data-testid="select-all"
      >
        Select all<span class="sr-only"> symbols</span>
      </Checkbox>
      <span>
        Readiness — each symbol against its bound strategy
        {#if readable.length > 0}
          <span data-testid="readiness-rollup">
            · <span class="text-buy">{counts.ready} ready</span> · {counts.watching} watching ·
            {counts.quiet} quiet{#if counts.nodata > 0}
              · {counts.nodata} no-data{/if}{#if counts.unreadable > 0}
              · {counts.unreadable} formula not readable{/if}
          </span>
        {/if}
      </span>
    </div>

    <ul role="list" class="divide-y text-(length:--font-size-secondary)">
      {#each pageBound as b (`${b.symbol}|${b.strategyId}`)}
        {@const row = byPair.get(readinessRowKey(b.symbol, b.strategyId))}
        {@const state = row?.state ?? ReadinessState.PENDING}
        {@const r = state === ReadinessState.RESOLVED ? row?.readiness : undefined}
        <li
          class="flex flex-wrap items-center gap-x-3 gap-y-1 py-1.5"
          data-testid="readiness-row-{b.symbol}"
        >
          {@render symbolBox(b)}
          {#if b.delisted}
            {@render delistedNote(b)}
          {:else}
            {#if r}
              {@const cue = readinessState(r)}
              <div class="flex shrink-0 items-center gap-2">
                <Progress
                  value={Math.round(r.conviction * 100)}
                  aria-label="Conviction of {b.symbol}"
                  class={['w-20', READINESS_BAR[cue]]}
                />
                <EnumBadge
                  render={{ ...READINESS_CUE[cue], label: stateLabel(r) }}
                  testId="readiness-cue-{cue}"
                />
              </div>
            {:else if state === ReadinessState.UNKNOWN}
              <span
                class="flex shrink-0 items-center gap-1 text-destructive"
                role="status"
                data-testid="readiness-unknown-{b.symbol}"
              >
                <TriangleAlert aria-hidden="true" class="size-3" />
                unavailable
              </span>
            {:else}
              <span
                role="status"
                aria-busy="true"
                aria-label="Readiness loading for {b.symbol}"
                data-testid="readiness-loading-{b.symbol}"
              >
                <Skeleton class="h-4 w-40" />
              </span>
            {/if}
            {#if inQueue.has(b.symbol.toUpperCase())}
              <EnumBadge render={IN_QUEUE_CUE} testId="in-queue" />
            {/if}
            <span class="min-w-0 flex-1 basis-24 font-mono wrap-anywhere text-muted-foreground">
              {r ? blockingCondition(r) : ''}
            </span>
            {#if r && isFiring(r)}
              <a
                href="/trader/positions/{r.symbol}?strategy={b.strategyId}"
                data-testid="jump-{b.symbol}"
                class="inline-flex min-h-11 min-w-11 shrink-0 items-center font-semibold text-primary-ink hover:underline"
              >
                Review<span class="sr-only"> {r.symbol}</span>
              </a>
            {/if}
          {/if}
          {@render rowControls(b)}
        </li>
      {/each}

      <!-- Unbound symbols are shown as not evaluated; none is given a binding it does not have. -->
      {#each unbound as b (b.symbol)}
        <li
          class="flex flex-wrap items-center gap-x-3 gap-y-1 py-1.5"
          data-testid="readiness-row-{b.symbol}"
        >
          {@render symbolBox(b)}
          {#if b.delisted}
            {@render delistedNote(b)}
          {:else}
            <span
              class="min-w-0 flex-1 basis-40 text-muted-foreground"
              data-testid="unbound-{b.symbol}"
            >
              not evaluated — bind a strategy
            </span>
          {/if}
          {@render rowControls(b)}
        </li>
      {/each}
    </ul>

    {#if pageStack.length > 0 || nextToken}
      <div class="flex items-center justify-end gap-2" data-testid="readiness-pagination">
        <Button variant="outline" disabled={pageStack.length === 0} onclick={goPrevious}>
          Previous<span class="sr-only"> page of watchlist rows</span>
        </Button>
        <Button variant="outline" disabled={!nextToken} onclick={goNext}>
          Next<span class="sr-only"> page of watchlist rows</span>
        </Button>
      </div>
    {/if}

    {#if readiness.error}
      <Alert.Root variant="destructive">
        <Alert.Description>Couldn't load readiness for this page.</Alert.Description>
      </Alert.Root>
    {/if}
  </div>
{/if}
