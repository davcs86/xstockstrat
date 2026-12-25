<script lang="ts">
  import { page } from '$app/state';
  import {
    Alert,
    Button,
    EmptyState,
    Page,
    PageHeader,
    toggleVariants,
  } from '@hom3lab/tenant-kit-ui';
  import Check from '@lucide/svelte/icons/check';
  import Plus from '@lucide/svelte/icons/plus';
  import { useIsMutating } from '@tanstack/svelte-query';
  import { APP_NAME } from '@/lib/app';
  import {
    WATCHLIST_WRITE_KEY,
    useDeleteWatchlist,
    useWatchlists,
  } from '@/lib/client/useWatchlists';
  import WatchlistDetail from '@/lib/components/insights/WatchlistDetail.svelte';

  // The watchlists as chips over the one that is open; which one is in the address (`?list=`), so a new
  // watchlist is opened by going to it. Without it, or once that list is gone, the first one is open.
  const watchlists = useWatchlists();
  const deleteWatchlist = useDeleteWatchlist();
  const writes = useIsMutating({ mutationKey: WATCHLIST_WRITE_KEY });

  const lists = $derived(watchlists.data?.watchlists ?? []);
  const selected = $derived(
    lists.find((wl) => wl.watchlistId === page.url.searchParams.get('list')) ?? lists[0] ?? null,
  );
  // No other list is opened while a write of this one is in flight or its answer is still being read.
  const settling = $derived(writes.current > 0 || watchlists.isFetching);
</script>

<svelte:head><title>Watchlists · {APP_NAME}</title></svelte:head>

<Page.Root>
  <PageHeader
    title="Watchlists"
    description="Ranked by how close each name is to firing a signal — not by price change. Pick a strategy to see each list's readiness."
  >
    {#snippet actions()}
      <Button href="/insights/watchlists/new" data-drawer="New watchlist">
        <Plus aria-hidden="true" />
        New watchlist
      </Button>
    {/snippet}
  </PageHeader>

  {#if watchlists.isLoading}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">Loading watchlists…</p>
  {:else if watchlists.error}
    <Alert.Root variant="destructive">
      <Alert.Description>Failed to load watchlists.</Alert.Description>
    </Alert.Root>
  {:else if lists.length === 0}
    <EmptyState title="No watchlists yet. Use “New watchlist” to create one.">
      <Button variant="outline" href="/insights/watchlists/new" data-drawer="New watchlist">
        New watchlist
      </Button>
    </EmptyState>
  {:else}
    <nav aria-label="Watchlists" class="flex flex-wrap gap-2" data-testid="watchlist-master">
      {#each lists as wl (wl.watchlistId)}
        {@const current = wl.watchlistId === selected?.watchlistId}
        <a
          href="/insights/watchlists?list={encodeURIComponent(wl.watchlistId)}"
          class={[toggleVariants({ pressed: current }), 'max-w-full', settling && 'opacity-50']}
          aria-current={current ? 'true' : undefined}
          aria-disabled={settling || undefined}
          data-sveltekit-noscroll
          onclick={(event) => {
            if (settling) event.preventDefault();
          }}
        >
          {#if current}<Check aria-hidden="true" class="size-3.5" />{/if}
          <span class="min-w-0 truncate">{wl.name}</span>
          <span class="text-muted-foreground tabular-nums">{wl.symbols.length}</span>
        </a>
      {/each}
    </nav>

    {#if selected}
      {#key selected.watchlistId}
        <WatchlistDetail
          watchlist={selected}
          disabled={watchlists.isFetching}
          onDelete={(id) => deleteWatchlist.mutate(id)}
        />
      {/key}
    {/if}
  {/if}
</Page.Root>
