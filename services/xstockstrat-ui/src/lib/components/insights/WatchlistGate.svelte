<script lang="ts">
  import type { Snippet } from 'svelte';
  import { Alert } from '@hom3lab/tenant-kit-ui';
  import type { Watchlist } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
  import { useWatchlists } from '@/lib/client/useWatchlists';
  import Skeleton from '@/lib/components/Skeleton.svelte';

  // A form of one watchlist: drawn once the watchlist is read, and saying so when it cannot be or is gone.
  let { watchlistId, children }: { watchlistId: string; children: Snippet<[Watchlist]> } = $props();
  const watchlists = useWatchlists();
  const watchlist = $derived(
    watchlists.data?.watchlists.find((wl) => wl.watchlistId === watchlistId),
  );
</script>

{#if watchlists.isError}
  <Alert.Root variant="destructive">
    <Alert.Description>Failed to load watchlists.</Alert.Description>
  </Alert.Root>
{:else if watchlists.isLoading}
  <Skeleton class="h-32 w-full" />
{:else if !watchlist}
  <Alert.Root variant="destructive">
    <Alert.Description>This watchlist no longer exists.</Alert.Description>
  </Alert.Root>
{:else}
  {@render children(watchlist)}
{/if}
