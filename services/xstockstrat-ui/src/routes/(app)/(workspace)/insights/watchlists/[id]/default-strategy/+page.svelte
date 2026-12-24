<script lang="ts">
  import {
    Button,
    Field,
    FormActions,
    FormCancel,
    FormFrame,
    NativeSelect,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { insightsPortfolioClient } from '@/lib/browserClients/insightsPortfolioClient';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { useStrategyDefinitions } from '@/lib/client/useStrategyDefinitions';
  import { UNBOUND, toApiStrategyId, useWatchlists } from '@/lib/client/useWatchlists';
  import WatchlistGate from '@/lib/components/insights/WatchlistGate.svelte';

  // The default is written alone (a masked update); it is given to bare symbols as they are added, and
  // changes no symbol that is already there.
  let { data } = $props();
  const back = $derived(`/insights/watchlists?list=${encodeURIComponent(data.watchlistId)}`);
  const watchlists = useWatchlists();
  const definitions = useStrategyDefinitions();
  const watchlist = $derived(
    watchlists.data?.watchlists.find((wl) => wl.watchlistId === data.watchlistId),
  );
  const liveStrategies = $derived(
    (definitions.data?.definitions ?? []).filter((s) => s.liveEnabled),
  );
  // The stored default stays a choice when its strategy is no longer live.
  const stored = $derived(watchlist?.defaultStrategyId ?? '');
  const storedIsListed = $derived(!stored || liveStrategies.some((s) => s.strategyId === stored));

  let strategyId = $state(UNBOUND);
  let seeded = false;
  $effect(() => {
    if (!watchlist || seeded) return;
    seeded = true;
    strategyId = watchlist.defaultStrategyId || UNBOUND;
  });

  const form = recordForm(() => ({
    back,
    invalidate: [['watchlists']],
    save: () =>
      insightsPortfolioClient.updateWatchlist({
        watchlistId: data.watchlistId,
        defaultStrategyId: toApiStrategyId(strategyId),
        updateMask: { paths: ['default_strategy_id'] },
      }),
    saved: 'Default strategy saved',
  }));
</script>

<FormFrame documentTitle="Default strategy · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader title="Default strategy" back={{ href: back, label: 'Watchlists' }} />
  {/snippet}
  <WatchlistGate watchlistId={data.watchlistId}>
    {#snippet children(watchlist)}
      <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
        <Field
          label="Default strategy for new symbols"
          hint="Given to symbols added without a strategy. Symbols already in {watchlist.name} keep theirs."
        >
          {#snippet children(control)}
            <NativeSelect {...control} name="defaultStrategyId" bind:value={strategyId}>
              <option value={UNBOUND}>None</option>
              {#if !storedIsListed}<option value={stored}>{stored}</option>{/if}
              {#each liveStrategies as s (s.strategyId)}
                <option value={s.strategyId}>{s.displayName || s.strategyId}</option>
              {/each}
            </NativeSelect>
          {/snippet}
        </Field>
        <FormActions>
          <Button
            type="submit"
            size="lg"
            class="flex-1"
            disabled={!form.ready}
            aria-busy={form.busy}
          >
            Save
          </Button>
          <FormCancel href={back} />
        </FormActions>
      </form>
    {/snippet}
  </WatchlistGate>
</FormFrame>
