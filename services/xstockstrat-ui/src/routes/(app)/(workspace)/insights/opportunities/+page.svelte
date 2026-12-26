<script lang="ts">
  import { onMount } from 'svelte';
  import {
    Alert,
    Button,
    EmptyState,
    Menu,
    NativeSelect,
    Page,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down';
  import {
    OpportunityAction,
    OpportunityActionTag,
    OpportunitySort,
    type Opportunity,
  } from '@xstockstrat/proto/analysis/v1/analysis_pb';
  import { APP_NAME } from '@/lib/app';
  import { useOhlcBars } from '@/lib/client/useOhlcBars';
  import { useOpportunities, useSetOpportunityAction } from '@/lib/client/useOpportunities';
  import RangeInput from '@/lib/components/RangeInput.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import OpportunityCard from '@/lib/components/insights/OpportunityCard.svelte';
  import { errMessage } from '@/lib/errMessage';

  // The ranked queue as conviction cards, one per symbol. The server filters, sorts and groups; nothing is
  // filtered or sorted again here.
  const MIN_CONVICTION_KEY = 'opportunities.minConviction';

  let minPercent = $state(0);
  let activeSources = $state<string[]>([]);
  let actionFilter = $state(String(OpportunityActionTag.UNSPECIFIED));
  let sort = $state(String(OpportunitySort.CONVICTION));
  // The last source facet the server gave. It is kept while a new key loads: emptying it would empty
  // `effectiveSources`, flip the key back and loop.
  let availableSources = $state<string[]>([]);
  let actionError = $state<string | null>(null);

  // A chosen source that left the queue is not sent, so the queue is never stranded on it; the choice stays.
  const effectiveSources = $derived(activeSources.filter((s) => availableSources.includes(s)));

  const queue = useOpportunities(() => ({
    minConviction: minPercent / 100,
    sources: effectiveSources,
    actionFilter: Number(actionFilter) as OpportunityActionTag,
    sort: Number(sort) as OpportunitySort,
  }));
  const setAction = useSetOpportunityAction();

  const first = $derived(queue.data?.pages[0]);
  const opportunities = $derived(queue.data?.pages.flatMap((p) => p.opportunities) ?? []);
  // One card a symbol, in the order the server first names each: its order keeps a symbol's rows together.
  const groups = $derived.by(() => {
    const out: { symbol: string; opps: Opportunity[] }[] = [];
    for (const o of opportunities) {
      const group = out.find((g) => g.symbol === o.symbol);
      if (group) group.opps.push(o);
      else out.push({ symbol: o.symbol, opps: [o] });
    }
    return out;
  });
  const ohlc = useOhlcBars(() => groups.map((g) => g.symbol));

  $effect(() => {
    const facet = first?.availableSources;
    if (!facet) return;
    if (
      facet.length !== availableSources.length ||
      facet.some((s, i) => s !== availableSources[i])
    ) {
      availableSources = [...facet];
    }
  });

  onMount(() => {
    const stored = Number(window.localStorage.getItem(MIN_CONVICTION_KEY) ?? NaN);
    if (Number.isFinite(stored)) minPercent = Math.round(Math.min(1, Math.max(0, stored)) * 100);
  });

  // The slider is the only writer, so the floor is stored as it moves and survives a reload.
  function setMinPercent(next: number) {
    minPercent = next;
    try {
      window.localStorage.setItem(MIN_CONVICTION_KEY, String(next / 100));
    } catch {
      // Storage may be unavailable (private mode): the floor still applies while the page is open.
    }
  }

  const act = (o: Opportunity, action: OpportunityAction) =>
    setAction.mutate(
      { opportunityKey: o.opportunityKey, action },
      { onSuccess: () => (actionError = null), onError: (e) => (actionError = errMessage(e)) },
    );

  const reviewHref = (o: Opportunity) =>
    o.strategyId
      ? `/trader/positions/${o.symbol}?strategy=${o.strategyId}`
      : `/trader/positions/${o.symbol}`;
</script>

<svelte:head><title>Opportunities · {APP_NAME}</title></svelte:head>

<Page.Root>
  <PageHeader
    title="Opportunities"
    description="Explained buy / trim / exit signals, ranked by conviction. The broker owns the ledger — you act with one confirmation."
  />

  <div class="flex flex-col gap-2">
    <div class="flex flex-wrap items-center gap-2">
      <Menu.Root>
        <Menu.Trigger variant="outline">
          <span class="sr-only">source filter:</span>
          {effectiveSources.length === 0
            ? 'All sources'
            : `${effectiveSources.length} ${effectiveSources.length === 1 ? 'source' : 'sources'}`}
          <ChevronsUpDown aria-hidden="true" class="size-4" />
        </Menu.Trigger>
        <Menu.Content align="start">
          <Menu.Item disabled={activeSources.length === 0} onSelect={() => (activeSources = [])}>
            All sources
          </Menu.Item>
          {#if availableSources.length > 0}<Menu.Separator />{/if}
          {#each availableSources as source (source)}
            <Menu.CheckboxItem
              checked={activeSources.includes(source)}
              onCheckedChange={(checked: boolean) =>
                (activeSources = checked
                  ? [...activeSources, source]
                  : activeSources.filter((s) => s !== source))}
            >
              {source}
            </Menu.CheckboxItem>
          {/each}
        </Menu.Content>
      </Menu.Root>
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <NativeSelect aria-label="action filter" bind:value={actionFilter}>
          <option value={String(OpportunityActionTag.UNSPECIFIED)}>Any action</option>
          <option value={String(OpportunityActionTag.ENTER)}>Enter</option>
          <option value={String(OpportunityActionTag.ADD)}>Add</option>
          <option value={String(OpportunityActionTag.REDUCE)}>Reduce</option>
        </NativeSelect>
        <NativeSelect aria-label="sort" bind:value={sort}>
          <option value={String(OpportunitySort.CONVICTION)}>Sort · Conviction</option>
          <option value={String(OpportunitySort.EXPIRY)}>Sort · Soonest expiry</option>
          <option value={String(OpportunitySort.SYMBOL_SCORE)}>Sort · Symbol score</option>
        </NativeSelect>
      </div>
    </div>
    <RangeInput
      label="min conviction"
      name="Minimum conviction"
      class="max-w-sm"
      bind:value={() => minPercent, setMinPercent}
    />
  </div>

  {#if actionError}
    <Alert.Root variant="destructive">
      <Alert.Description>{actionError}</Alert.Description>
    </Alert.Root>
  {/if}

  {#if queue.isLoading}
    <div class="flex flex-col gap-3" data-testid="opportunities-loading-desktop">
      {#each { length: 5 }, i (i)}<Skeleton class="h-28 w-full" />{/each}
    </div>
  {:else if queue.error}
    <Alert.Root variant="destructive">
      <Alert.Description>Failed to load opportunities.</Alert.Description>
    </Alert.Root>
  {:else if first?.computeFailed}
    <!-- A compute that keeps failing is an error, neither a wait without end nor an empty queue. -->
    <Alert.Root variant="destructive" data-testid="opportunities-compute-failed-desktop">
      <Alert.Description>
        Couldn’t compute your opportunities. This usually clears on its own — try again shortly.
      </Alert.Description>
    </Alert.Root>
  {:else if first?.computing}
    <div class="flex flex-col gap-3" data-testid="opportunities-computing-desktop">
      <p class="text-(length:--font-size-secondary) text-muted-foreground">
        Computing your opportunities…
      </p>
      <Skeleton class="h-28 w-full" />
    </div>
  {:else if opportunities.length === 0}
    <EmptyState
      title="No opportunities match the filter"
      description="Loosen the min-conviction slider or clear the source chips to see more."
    />
  {:else}
    {#each groups as group (group.symbol)}
      <OpportunityCard
        symbol={group.symbol}
        opps={group.opps}
        ohlc={ohlc.bars.get(group.symbol)}
        showSymbolScore={Number(sort) === OpportunitySort.SYMBOL_SCORE}
        {reviewHref}
        onSnooze={(o) => act(o, OpportunityAction.SNOOZE)}
        onDismiss={(o) => act(o, OpportunityAction.DISMISS)}
        onTake={(o) => act(o, OpportunityAction.TAKE)}
      />
    {/each}
  {/if}

  {#if queue.hasNextPage}
    <div class="flex justify-center">
      <Button
        variant="outline"
        disabled={queue.isFetchingNextPage}
        data-testid="load-more-opportunities"
        onclick={() => void queue.fetchNextPage()}
      >
        {queue.isFetchingNextPage ? 'Loading…' : 'Load more'}
      </Button>
    </div>
  {/if}
</Page.Root>
